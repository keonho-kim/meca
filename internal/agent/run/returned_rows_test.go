// Purpose: Preserve computed selections while reducing the original collection in every output channel.
// Pattern: Scripted decisions over real project search, workerd and SQLite history.
// Usage: go test ./internal/agent/run -run TestReturnedRows
// Related: internal/agent/run/original_values.go, internal/agent/run/code_finish.go.
package run

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/testfs"
)

func TestReturnedRows(t *testing.T) {
	testfs.Home(t, t.TempDir())
	r, root, _, _ := historyRunner(t)
	var text strings.Builder
	for i := range 80 {
		fmt.Fprintf(&text, "fetch('https://example.org/orders/%05d');\n", i*2)
	}
	path := filepath.Join(root, "orders.ts")
	if err := os.WriteFile(path, []byte(text.String()), 0600); err != nil {
		t.Fatal(err)
	}
	const search = `await tools.io({action:"search",path:"orders.ts",query:"fetch($$$ARGS)",language:"ts"})`
	g := &generator{replies: []string{codeCall(search), codeCall(`
 const {value}= ` + search + `
 const rows=value.entries
 console.log(rows)
 return {count:rows.length,original:rows,encoded:JSON.stringify(rows),edited:rows.map(e=>({...e,line:e.line+10})),selected:rows.slice(1)}
 `), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "inspect orders", emit); err != nil {
		t.Fatal(err)
	}
	if got := latestCodeOutput(g.requests[1]); !strings.Contains(got, `"rowCount":80`) || len(got) >= text.Len() {
		t.Fatalf("missing automatic preview: %.140s", got)
	}
	var out struct {
		Sources []string
		Result  struct {
			Original         json.RawMessage
			Encoded          string
			Count            int
			Edited, Selected []struct {
				Line int
				Text string
			}
		}
		Console struct{ Stdout string }
	}
	if err := json.Unmarshal([]byte(latestCodeOutput(g.requests[2])), &out); err != nil {
		t.Fatal(err)
	}
	v := out.Result
	var receipt struct {
		Count int `json:"rowCount"`
	}
	if json.Unmarshal(v.Original, &receipt) != nil || receipt.Count != 80 || len(out.Sources) != 1 || strings.Contains(latestCodeOutput(g.requests[2]), "tools.history(") || v.Encoded != string(v.Original) || strings.TrimSpace(out.Console.Stdout) != v.Encoded {
		t.Fatalf("different preview channels: %.120s", v.Original)
	}
	if v.Count != 80 || len(v.Edited) != 80 || v.Edited[0].Line != 11 || len(v.Selected) != 79 || v.Selected[0].Line != 2 || !strings.Contains(v.Selected[78].Text, "00158") {
		t.Fatal("changed calculated data")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	ref := tool.RestoreCall(out.Sources[0])
	g.replies = append(g.replies, codeCall("return ("+ref+").value.entries"), codeCall("return ("+ref+").value.entries?.at(37)"), "done")
	if _, err := r.Run(t.Context(), "recover", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[4]), `"rowCount":80`) || !strings.Contains(latestCodeOutput(g.requests[5]), "00074") {
		t.Fatal("lost original or failed to project unchanged history")
	}
}

func TestReturnedRowsLargeEdit(t *testing.T) {
	r, root, _, _ := historyRunner(t)
	original := strings.Repeat("source", 7500)
	if err := os.WriteFile(filepath.Join(root, "original"), []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`
 const {value}=await tools.io({action:"read",path:"original"})
 return {raw:value.text,updated:value.text+"-revised"}
 `), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "compare", emit); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Result struct {
			Raw     string
			Updated string
		}
	}
	if json.Unmarshal([]byte(latestCodeOutput(g.requests[1])), &out) != nil || out.Result.Updated != original+"-revised" || out.Result.Raw != original {
		t.Fatal("a large input hid its edited sibling")
	}
	// The same selection under real context pressure keeps the derived
	// sibling, but the recoverable original becomes a preview.
	g.replies = append(g.replies, g.replies[0], "done")
	r.Generator = boundaryModel(func(ctx context.Context, req model.Request, emit func(model.Event) error) error {
		if err := emit(model.Event{InputBudget: &model.InputBudget{Window: 65536, InputTokens: 30000, OutputTokens: 8192}}); err != nil {
			return err
		}
		return g.Generate(ctx, req, emit)
	})
	if _, err := r.Run(t.Context(), "compare again", emit); err != nil {
		t.Fatal(err)
	}
	var tight struct {
		Result struct {
			Raw     returnedPreview
			Updated string
		}
	}
	if json.Unmarshal([]byte(latestCodeOutput(g.requests[3])), &tight) != nil || tight.Result.Updated != original+"-revised" || !tight.Result.Raw.Truncated || tight.Result.Raw.Saved == "" {
		t.Fatal("context pressure lost the transformed result or original reference")
	}
}

// An app supplies arbitrary field names. A diagnostic that repeats the exact
// same bytes must remain available even when its sibling is condensed.
func TestReturnedRowsExternal(t *testing.T) {
	r, _, _, _ := historyRunner(t)
	var rows []map[string]any
	for i := range 80 {
		rows = append(rows, map[string]any{"category": "category for the current workspace", "position": i})
	}
	raw, _ := json.Marshal(map[string]any{"matches": rows, "warnings": rows})
	r.Tools = &executor{outcomes: []tool.Result{{Content: raw}}}
	g := &generator{replies: []string{codeCall(`const {value}=await tools.app({action:"inspect_fixture",args:{path:"report"}}); return value`), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "inspect", emit); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Result struct {
			Matches  struct{ RowCount int }
			Warnings []json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(latestCodeOutput(g.requests[1])), &out); err != nil || out.Result.Matches.RowCount != len(rows) || len(out.Result.Warnings) != len(rows) {
		t.Fatal("lost app rows or warnings", err)
	}
}
