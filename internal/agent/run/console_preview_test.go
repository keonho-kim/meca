// Purpose: Exercise original, computed and JSON-wrapped stdout through the same projection.
// Pattern: Real workerd calls backed by an isolated SQLite journal.
// Usage: go test ./internal/agent/run -run TestConsolePreview.
// Related: internal/agent/run/console_preview.go, internal/agent/run/returned_text_test.go.
package run

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/testfs"
)

func TestConsolePreview(t *testing.T) {
	testfs.Home(t, t.TempDir())
	r, root, _, _ := historyRunner(t)
	paths := receiptPaths()
	if err := os.WriteFile(filepath.Join(root, "paths"), []byte(paths), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`
 const {value}=await tools.io({action:"read",path:"paths"})
 console.log("목록", value.text, "끝")
 console.info({source:value.text,count:value.text.trim().split("\n").length})
 console.log(JSON.stringify([{value}], null, 2))
 process.stdout.write(JSON.stringify({file:value.text}))
 console.warn(value.text)
 return {edited:value.text.replace("00044","updated"), encoded:JSON.stringify({original:value.text,n:120})}
 `), "done"}}
	r.Generator = g
	var original struct{ Console struct{ Stdout string } }
	if _, err := r.Run(t.Context(), "inspect", func(e record.Event) error {
		if e.Kind == "tool_succeeded" && e.CodeStats != nil {
			return json.Unmarshal(e.Output, &original)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Refs    []string `json:"saved_outputs"`
		Console struct{ Stdout, Stderr string }
		Result  struct{ Edited, Encoded string }
	}
	if err := json.Unmarshal([]byte(latestCodeOutput(g.requests[1])), &out); err != nil {
		t.Fatal(err)
	}
	text := out.Console.Stdout
	if !strings.Contains(original.Console.Stdout, paths) || len(out.Refs) != 1 || len(text) >= len(original.Console.Stdout)/2 {
		t.Fatal("missing original or recoverable console preview")
	}
	if !strings.HasPrefix(text, "목록 ") || !strings.Contains(text, " 끝\n") || !strings.Contains(text, `"count":120`) || strings.Count(text, `"saved_output"`) != 4 {
		t.Fatalf("lost labels or nested results: %.150s", text)
	}
	if out.Console.Stderr != paths+"\n" || out.Result.Edited != strings.Replace(paths, "00044", "updated", 1) {
		t.Fatal("modified diagnostic or selected output")
	}
	var encoded struct {
		Original returnedPreview
		N        int
	}
	if json.Unmarshal([]byte(out.Result.Encoded), &encoded) != nil || encoded.N != 120 || encoded.Original.Saved != out.Refs[0] || !encoded.Original.Truncated {
		t.Fatal("serialized result lost its structure or bypassed the preview")
	}
	g.replies = append(g.replies, codeCall("console.log(("+out.Refs[0]+").value.text)"), "done")
	if _, err := r.Run(t.Context(), "restore", emit); err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal([]byte(latestCodeOutput(g.requests[3])), &out) != nil || !strings.Contains(out.Console.Stdout, `"truncated":true`) || strings.Contains(out.Console.Stdout, "00044.pdf") {
		t.Fatal("console bypassed the history preview")
	}
}
