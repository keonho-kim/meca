// Purpose: Verify compaction uses concise outcomes while leaving source history unchanged.
// Pattern: Projection contract tests.
// Usage: go test ./internal/storage/history -run TestCompaction.
// Related: internal/storage/history/compaction.go.
package history

import (
	"encoding/json"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

func TestCompactionOmitsDuplicateAuditRecords(t *testing.T) {
	page := []Record{
		{Sequence: 1, Kind: "message", Message: modelapi.Message{Role: "user", Content: "Preserve this exact request"}},
		{Sequence: 3, Kind: "event", Event: runrecord.Event{Kind: "tool_proposed"}},
		{Sequence: 5, Kind: "event", Event: runrecord.Event{Kind: "tool_failed", Operation: &tool.Operation{Name: "execute_command", Command: "go test ./...", Status: "tool_failed", Process: &tool.ProcessOutcome{Status: "exited", ExitCode: 1, Diagnostic: "parser failed"}, Changes: []tool.FileChange{{Action: "edit_file", Path: "a.go"}}}, Output: json.RawMessage(`{"stdout":"raw large log"}`)}},
		{Sequence: 6, Kind: "message", Message: modelapi.Message{Role: "tool", Content: `{"Content":"important source excerpt","Digest":"irrelevant hash","anchors":["metadata"]}`}},
	}
	original, _ := json.Marshal(page)
	records, err := Compaction(page)
	if err != nil || len(records) != 3 {
		t.Fatalf("%+v %v", records, err)
	}
	body, _ := json.Marshal(records)
	for _, want := range []string{"Preserve this exact request", "exit=1", "parser failed", "a.go", "important source excerpt"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, unwanted := range []string{"duplicate audit", "raw large log", "irrelevant hash", "anchors"} {
		if strings.Contains(string(body), unwanted) {
			t.Errorf("unnecessary source: %s", unwanted)
		}
	}
	after, _ := json.Marshal(page)
	if string(original) != string(after) {
		t.Fatal("projection changed original records")
	}
}

func TestCompactionDoesNotInventExitCodesForActiveCommands(t *testing.T) {
	for _, status := range []string{"waiting", "running", "finalizing"} {
		records, err := Compaction([]Record{{Sequence: 1, Kind: "event", Event: runrecord.Event{Operation: &tool.Operation{Name: "execute_command", Process: &tool.ProcessOutcome{CommandID: "cmd_active", Status: status}}}}})
		if err != nil || len(records) != 1 || strings.Contains(records[0].Text, "exit=") {
			t.Fatal("active command became a completed observation", records, err)
		}
	}
}

func TestCompactionDistinguishesUnfinishedClaimsFromOutcomes(t *testing.T) {
	records, err := Compaction([]Record{
		{Sequence: 1, Kind: "message", Message: modelapi.Message{Role: "assistant", Content: "All files have been created", Incomplete: true, Reasoning: "unfinished thinking"}},
		{Sequence: 2, Kind: "event", Event: runrecord.Event{Kind: "thinking", Thinking: "unfinished thinking"}},
		{Sequence: 3, Kind: "event", Event: runrecord.Event{Kind: "tool_failed", Text: "write failed: permission denied"}},
		{Sequence: 4, Kind: "message", Message: modelapi.Message{Role: "user", Content: "Create only README.md now"}},
	})
	if err != nil || len(records) != 3 {
		t.Fatalf("records=%+v err=%v", records, err)
	}
	if records[0].Role != "unfinished_assistant_draft" || records[0].Text != "All files have been created" || records[1].Role != "failure" || records[2].Role != "user" {
		t.Fatalf("draft promoted to outcome or evidence lost: %+v", records)
	}
	body, _ := json.Marshal(records)
	if strings.Contains(string(body), "unfinished thinking") {
		t.Fatal("unfinished thinking reached compaction")
	}
}

func TestCompactionDoesNotReplayBrowserPages(t *testing.T) {
	rows := []Record{
		{Sequence: 1, Kind: "message", Message: modelapi.Message{Role: "tool", ToolName: tool.BrowserInspect, Content: `{"text":"consumed detail","next_cursor":"id"}`, TransientObservation: true}},
		{Sequence: 2, Kind: "message", Message: modelapi.Message{Role: "assistant", Content: "Relevant finding"}},
		{Sequence: 3, Kind: "message", Message: modelapi.Message{Role: "tool", ToolName: "read_file", Content: `{"text":"file details"}`}},
	}
	records, err := Compaction(rows)
	if err != nil || len(records) != 2 || records[0].Text != "Relevant finding" || !strings.Contains(records[1].Text, "file details") {
		t.Fatal(records, err)
	}
}
