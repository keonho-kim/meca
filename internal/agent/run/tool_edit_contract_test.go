// Purpose: Verify ordinary edits and the recovery of invalid edit metadata.
// Pattern: Scripted filesystem integration test.
// Usage: go test ./internal/agent/run -run TestToolReadThenEdit.
// Related: internal/tools/local/prepare.go, internal/agent/run/action_result.go.
package run

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestToolReadThenEditIsAutomatic(t *testing.T) {
	r := batchRunner(t, nil)
	root := r.project
	path := filepath.Join(root, "note.txt")
	if err := os.WriteFile(path, []byte("name: demo\nstatus: pending\ncount: 3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{nativeCall("read_file", map[string]any{"path": "note.txt"}), "missing read result", "Updated the requested second line."}}
	r.Generator = g
	result, err := r.Run(context.Background(), "Read note.txt and change only status: pending to status: done.",

		func(e runrecord.Event) error {
			if e.Kind == "tool_succeeded" && e.Call != nil && e.Call.Name == "read_file" {
				var read struct{ Content string }
				if err := json.Unmarshal(e.Output, &read); err != nil {
					return err
				}
				old := strings.SplitAfter(read.Content, "\n")[1]
				g.replies[1] = nativeCall("patch_file", map[string]any{"path": "note.txt", "diff": "@@\n-" + old + "+status: done"})
			}
			return nil
		})
	if err != nil || result.Status != runrecord.Answered {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "name: demo\nstatus: done\ncount: 3\n" {
		t.Fatalf("content=%q error=%v", got, err)
	}

}

func TestInvalidEditReturnsPairedFeedback(t *testing.T) {
	r := batchRunner(t, nil)
	root, journal := r.project, r.log
	const observed = "inspection evidence for the edit"
	read := toolapi.Call{ID: "inspect", Name: toolapi.BrowserInspect, Arguments: json.RawMessage(`{"view":"text"}`)}
	journal.messages = append(journal.messages,
		modelapi.Message{Role: "assistant", Calls: []toolapi.Call{read}},
		modelapi.Message{Role: "tool", ToolCallID: read.ID, ToolName: read.Name, Content: observed, TransientObservation: true},
	)
	path := filepath.Join(root, "note.txt")
	if err := os.WriteFile(path, []byte("status: pending\n"), 0600); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"path": "note.txt", "diff": "@@\n-status: pending\n+status: done"}
	invalid := codeCall(`return await tools.io({action:"patch",path:"note.txt",diff:JSON.parse("false")})`)
	g := &generator{replies: []string{invalid, nativeCall("patch_file", args), "Status updated."}}
	r.Generator = g
	result, err := r.Run(t.Context(), "Update the status.", emit)
	if err != nil || result.Status != runrecord.Answered || len(g.requests) != 3 {
		t.Fatalf("result=%+v requests=%d err=%v", result, len(g.requests), err)
	}
	if !containsPage(g.requests[1].Messages, observed) || containsPage(g.requests[2].Messages, observed) {
		t.Fatal("inspection evidence should remain through correction and retire after the corrected call")
	}
	for _, message := range g.requests[1].Messages {
		if message.Role == "tool" && message.ToolCallID == "call_1" {
			if !strings.Contains(message.Content, "tools.io(") || !strings.Contains(message.Content, "diff") || !strings.Contains(message.Content, "boolean") {
				t.Fatalf("unexpected edit correction: %s", message.Content)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "status: done\n" {
				t.Fatalf("corrected edit produced %q: %v", got, err)
			}
			return
		}
	}
	t.Fatal("missing paired tool result")
}

func TestRepeatedMissingContentStopsBeforeEffects(t *testing.T) {
	r := batchRunner(t, nil)
	root, journal := r.project, r.log
	invalid := nativeCall("write_file", map[string]any{"path": "unexpected"})
	g := &generator{replies: []string{invalid, invalid, invalid, invalid, invalid, invalid, "unproductive loop"}}
	r.Generator = g
	result, err := r.Run(t.Context(), "Create a file.", emit)
	if err == nil || len(g.requests) != repeatLimit || result.Status != runrecord.Stopped {
		t.Fatalf("result=%+v requests=%d err=%v", result, len(g.requests), err)
	}
	if _, err := os.Stat(filepath.Join(root, "unexpected")); !os.IsNotExist(err) {
		t.Fatalf("rejected write had an effect: %v", err)
	}
	count := 0
	for _, message := range journal.messages {
		if message.Role == "assistant" && message.PreserveObservations {
			count++
		}
	}
	if count != repeatLimit {
		t.Fatalf("rejected decisions=%d", count)
	}
}
