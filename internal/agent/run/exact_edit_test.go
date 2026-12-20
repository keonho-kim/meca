// Purpose: Verify shell inspection followed by exact-text editing preserves frozen targets and line positions.
// Pattern: Agent and filesystem integration test.
// Usage: go test ./internal/agent/run -run TestExactEditDialogue.
// Related: internal/tools/local/textedit/edit.go, internal/agent/run/codemode.go.
package run

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func TestExactEditDialogue(t *testing.T) {
	r, _, project, j, _ := realBatchRunner(t, nil)
	if err := os.WriteFile(filepath.Join(project, "a"), []byte("first\nsecond\nlast\n"), 0600); err != nil {
		t.Fatal(err)
	}
	script := &generator{replies: []string{
		nativeCall("execute_command", map[string]any{"command": "cat a"}),
		nativeCall("edit_file", map[string]any{"path": "a", "old_text": "second\n", "new_text": "second changed\n"}),
		nativeCall("execute_command", map[string]any{"command": "test -f a"}), "Updated a at line 2 and checked it",
	}}
	r.Generator = script

	result, err := r.Run(context.Background(), "change the second line", emit)
	if err != nil || result.Status != runrecord.Answered || len(script.requests) != 4 {
		t.Fatalf("%+v %v", result, err)
	}
	content, err := os.ReadFile(filepath.Join(project, "a"))
	if err != nil || string(content) != "first\nsecond changed\nlast\n" {
		t.Fatalf("%q %v", content, err)
	}
	var text strings.Builder
	for _, message := range script.requests[len(script.requests)-1].Messages {
		text.WriteString(message.Content)
	}
	if !strings.Contains(text.String(), `"changed":true`) || strings.Contains(text.String(), "NewStartLine") {
		t.Fatal("expected a compact edit receipt")
	}
	for _, e := range j.events {
		if op := e.Operation; op != nil && op.Name == "edit_file" && len(op.Changes) == 1 {
			if lines := op.Changes[0].Lines; len(lines) == 1 && lines[0].NewStartLine == 2 && lines[0].NewEndLine == 2 {
				return
			}
		}
	}
	t.Fatal("edit location missing from journal")
}
