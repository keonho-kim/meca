// Purpose: Verify explicit Code Mode results preserve calculations and recoverable source text.
// Pattern: Scripted model decisions with real execution and a private SQLite journal.
// Usage: go test ./internal/agent/run -run TestReturnedText.
// Related: internal/agent/run/returned_text.go, internal/agent/run/code_history_test.go.
package run

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/testfs"
)

func receiptPaths() string {
	var paths strings.Builder
	for i := range 120 {
		fmt.Fprintf(&paths, "exports/store/receipts/order-%05d.pdf\n", i*2+i/60)
	}
	return paths.String()
}

type returnedPreview struct {
	Preview   string
	Truncated bool
	Saved     string `json:"saved_output"`
}

func TestReturnedTextMixedResult(t *testing.T) {
	testfs.Home(t, t.TempDir())
	r, _, _, _ := historyRunner(t)
	paths := receiptPaths()
	raw, _ := json.Marshal(map[string]any{"content": []any{map[string]string{"type": "text", "text": paths}}})
	tools := mcpTools{&executor{outcomes: []tool.Result{{Content: raw}}}}
	r.Tools = tools
	g := &generator{replies: []string{codeCall(`
const {value} = await tools.mcp({action:"tools/call",server:"sample",params:{name:"manifest"}})
const [{text}] = value.content as {text:string}[]
return [{source:value, count:text.trim().split("\n").length, revised:text.replace("00044","updated")}]`), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "inspect", emit); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Result []struct {
			Source struct {
				Content []struct{ Text returnedPreview }
			}
			Count   int
			Revised string
		}
	}
	body := latestCodeOutput(g.requests[1])
	if err := json.Unmarshal([]byte(body), &out); err != nil || len(out.Result) != 1 || len(out.Result[0].Source.Content) != 1 {
		t.Fatalf("missing nested result: %v %.180s", err, body)
	}
	row := out.Result[0]
	p := row.Source.Content[0].Text
	if !p.Truncated || p.Preview == "" || p.Saved == "" || len(p.Preview) >= len(paths) {
		t.Fatal("missing recoverable preview")
	}
	if row.Count != 120 || row.Revised != strings.Replace(paths, "00044", "updated", 1) {
		t.Fatal("script lost source data or its transformed result was shortened")
	}
	g.replies = append(g.replies, codeCall("return ("+p.Saved+").value.text?.split(\"\\n\")[22]"), "done")
	if _, err := r.Run(t.Context(), "recover", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[3]), "order-00044.pdf") || tools.executed != 1 {
		t.Fatal("History lost or repeated the MCP result")
	}
}

func TestReturnedTextFile(t *testing.T) {
	testfs.Home(t, t.TempDir())
	r, root, _, _ := historyRunner(t)
	if err := os.WriteFile(filepath.Join(root, "manifest"), []byte(receiptPaths()), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`const {value}=await tools.io({action:"read",path:"manifest"}); return value.text`), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "inspect", emit); err != nil {
		t.Fatal(err)
	}
	var out struct{ Result returnedPreview }
	body := latestCodeOutput(g.requests[1])
	if json.Unmarshal([]byte(body), &out) != nil || !out.Result.Truncated || out.Result.Preview == "" || out.Result.Saved == "" {
		t.Fatalf("missing direct file preview: %.180s", body)
	}
}

func TestReturnedTextCommandStreams(t *testing.T) {
	testfs.Home(t, t.TempDir())
	r, root, _, _ := historyRunner(t)
	paths := receiptPaths()
	if err := os.WriteFile(filepath.Join(root, "paths"), []byte(paths), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`
 const {value}=await tools.command({action:"run",command:"cat paths; cat paths >&2; echo warning >&2"})
 return {output:[value.stdout,value.stdout],warning:value.stderr,exit:value.exitCode}
 `), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "inspect", emit); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Result struct {
			Output  []returnedPreview
			Warning string
			Exit    int
		}
	}
	body := latestCodeOutput(g.requests[1])
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	v := out.Result
	if len(v.Output) != 2 || !v.Output[0].Truncated || v.Output[0] != v.Output[1] || v.Warning != paths+"warning\n" || v.Exit != 0 {
		t.Fatalf("lost command output or diagnostics: %.180s", body)
	}
}

func TestHistoryUsesOriginalsAndSelectiveDisplay(t *testing.T) {
	r, _, _, _ := historyRunner(t)
	paths := receiptPaths()
	raw, _ := json.Marshal(map[string]any{"content": []any{map[string]string{"type": "text", "text": paths}}})
	tools := mcpTools{&executor{outcomes: []tool.Result{{Content: raw}}}}
	r.Tools = tools
	g := &generator{replies: []string{codeCall(`return (await tools.mcp({action:"tools/call",server:"sample",params:{name:"list"}})).value.text`), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "read", emit); err != nil {
		t.Fatal(err)
	}
	var p struct{ Result returnedPreview }
	if json.Unmarshal([]byte(latestCodeOutput(g.requests[1])), &p) != nil || p.Result.Saved == "" {
		t.Fatal("missing saved reference")
	}
	ref := p.Result.Saved
	g.replies = append(g.replies, codeCall(`const {value}= `+ref+`; ({full:value.text,length:value.text?.length})`), codeCall(ref), codeCall(`return (`+ref+`).value.text?.trimEnd().split("\n").at(-1)`), "done")
	if _, err := r.Run(t.Context(), "verify", emit); err != nil {
		t.Fatal(err)
	}
	var v struct {
		Result struct {
			Full   returnedPreview
			Length int
		}
	}
	if json.Unmarshal([]byte(latestCodeOutput(g.requests[3])), &v) != nil || v.Result.Length != len(paths) || !v.Result.Full.Truncated {
		t.Fatal("lost raw input or repeated its full display")
	}
	if got := latestCodeOutput(g.requests[4]); !strings.Contains(got, `"truncated":true`) || strings.Contains(got, "00044.pdf") {
		t.Fatal("automatic history bypassed summary")
	}
	var restored struct{ Result string }
	if json.Unmarshal([]byte(latestCodeOutput(g.requests[5])), &restored) != nil || restored.Result != "exports/store/receipts/order-00239.pdf" || tools.executed != 1 {
		t.Fatal("history omitted the last line or repeated the source")
	}
}
