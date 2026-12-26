// Purpose: Verify memory counters, compaction tails and large records.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/storage/sqlite.
// Related: internal/storage/sqlite/memory.go, internal/storage/sqlite/memory_sources.go, internal/storage/sqlite/memory_boundary.go.
package sqlite

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/compact"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

func TestMemoryCountersAndOriginalHistory(t *testing.T) {
	ctx := context.Background()
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	session := store.Session()
	if err = store.AppendMessage(ctx, session.ID, modelapi.Message{Role: "user", Content: "goal"}); err != nil {
		t.Fatal(err)
	}
	if err = store.AddContextTokens(ctx, session.ID, compact.TokenCount{Amount: 256000, Kind: "request"}); err != nil {
		t.Fatal(err)
	}
	mark, err := store.MemoryWatermark(ctx, session.ID, 0)
	if err != nil || mark.Tokens != 256000 {
		t.Fatalf("counter: %+v %v", mark, err)
	}
	memory := compact.Memory{Revision: 1, Through: mark.Timeline, UsageThrough: mark.Usage, Markdown: "## Requests\n- goal"}
	if err = store.InstallMemory(ctx, session.ID, 0, memory); err != nil {
		t.Fatal(err)
	}
	if err = store.InstallMemory(ctx, session.ID, 0, memory); err == nil {
		t.Fatal("stale memory replaced committed revision")
	}
	mark, err = store.MemoryWatermark(ctx, session.ID, memory.UsageThrough)
	if err != nil || mark.Tokens != 0 {
		t.Fatalf("watermark not reset: %+v %v", mark, err)
	}
	history, err := store.ContextMessages(ctx, session.ID, 0, 16*1024*1024, true, nil)
	if err != nil || len(history) != 1 || history[0].Content != "goal" {
		t.Fatal("original history lost")
	}
	if err = store.AddContextTokens(ctx, session.ID, compact.EstimateBytes(3)); err != nil {
		t.Fatal(err)
	}
	mark, err = store.MemoryWatermark(ctx, session.ID, memory.UsageThrough)
	if err != nil || mark.Tokens != 1 || !mark.Estimated {
		t.Fatalf("new usage: %+v %v", mark, err)
	}
}
func TestMemoryProjectsStepChanges(t *testing.T) {
	ctx := context.Background()
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	session := store.Session()

	cp := runrecord.Checkpoint{ID: "task", Objective: "goal", Status: runrecord.Running, Phase: "execution", InstructionsDigest: strings.Repeat("a", 64)}
	if err = store.RecordEvent(ctx, session.ID, runrecord.Event{Kind: "run_checkpoint", Checkpoint: &cp}); err != nil {
		t.Fatal(err)
	}
	op := toolapi.Operation{RunID: "task", CallID: "call", Name: "write_file", Status: "tool_succeeded", Changes: []toolapi.FileChange{{Action: "write_file", Path: "src/session.go"}}}
	if err = store.RecordEvent(ctx, session.ID, runrecord.Event{Kind: "tool_succeeded", Operation: &op}); err != nil {
		t.Fatal(err)
	}
	check := toolapi.Operation{Name: "execute_command", Status: "tool_succeeded", Command: "go test ./...",
		Process: &toolapi.ProcessOutcome{Status: "exited", ExitCode: 1, Diagnostic: "validation failed"}}
	if err = store.RecordEvent(ctx, session.ID, runrecord.Event{Kind: "command_finished", Operation: &check, ErrorCode: diag.ProcessFailed, Output: json.RawMessage(`{"stderr":"raw log"}`)}); err != nil {
		t.Fatal(err)
	}
	mark, err := store.MemoryWatermark(ctx, session.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	records, _, err := store.MemoryRecords(ctx, session.ID, 0, mark.Timeline)
	if err != nil || len(records) != 2 {
		t.Fatalf("projection: %+v %v", records, err)
	}
	failure := records[1]
	if !strings.Contains(records[0].Text, "src/session.go") || failure.Role != "failure" || !strings.Contains(failure.Text, diag.ProcessFailed) ||
		!strings.Contains(failure.Text, "exit=1") || strings.Contains(failure.Text, "validation failed") || strings.Contains(failure.Text, "go test") || strings.Contains(failure.Text, "raw log") {
		t.Fatal("lost the changed file or subsequent command failure", records)
	}
}

func TestCompactionSelectsComputedResultsAndKeepsOriginals(t *testing.T) {
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx, id := t.Context(), store.Session().ID
	large := `{"result":"` + strings.Repeat("large output", 8000) + `"}`
	var ref runrecord.EventReference
	for _, tc := range []struct{ call, status, body string }{
		{"empty", "value", `{"result":null}`},
		{"receipt", "undefined", `{"fallback":{"outputs":[]}}`},
		{"console", "undefined", `{"console":["computed value"]}`},
		{"small", "value", `{"result":"verified condition"}`},
		{"bulk", "value", large},
	} {
		c := toolapi.Call{ID: tc.call, Name: "codemode", Arguments: json.RawMessage(`{"code":"return value"}`)}
		m := modelapi.Message{Role: "tool", ToolName: c.Name, ToolCallID: c.ID, Content: tc.body}
		e := runrecord.Event{Kind: "tool_succeeded", CallID: c.ID, Call: &c, Output: json.RawMessage(tc.body),
			CodeStats: &runrecord.CodeStats{Status: "completed", ReturnStatus: tc.status}}
		if err := store.Commit(ctx, id, []runrecord.Entry{{Message: &m}, {Event: &e, Receipt: &ref}}); err != nil {
			t.Fatal(err)
		}
	}
	mark, err := store.MemoryWatermark(ctx, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	count, size, err := store.CompactionSpan(ctx, id, 0, mark.Timeline)
	if err != nil || count != 5 || size < int64(len(large)) {
		t.Fatal(count, size, err)
	}
	page, _, err := store.MemoryRecords(ctx, id, 0, mark.Timeline)
	if err != nil || len(page) != 3 || strings.Contains(page[0].Text, "computed value") || strings.Contains(page[1].Text, "verified condition") ||
		!strings.Contains(page[2].Text, "r"+strconv.FormatInt(ref.Sequence, 10)) || strings.Contains(page[2].Text, "large output") {
		t.Fatalf("selected=%d err=%v", len(page), err)
	}
	body, err := store.ReadToolOutput(ctx, ref)
	if err != nil || string(body) != large {
		t.Fatal("original result lost", err)
	}
}

func TestMemoryUsesLatestRequestContextInsteadOfCumulativeCost(t *testing.T) {
	ctx := context.Background()
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	id := store.Session().ID
	// Billed generation usage stays independent of the latest context sample.
	if err = store.RecordEvent(ctx, id, runrecord.Event{Kind: "usage", Usage: &modelapi.TokenUsage{Input: 900000, Output: 10}}); err != nil {
		t.Fatal(err)
	}
	for _, count := range []compact.TokenCount{{Amount: 199999, Kind: "request"}, {Amount: 1, Kind: "request"}} {
		if err = store.AddContextTokens(ctx, id, count); err != nil {
			t.Fatal(err)
		}
	}
	mark, err := store.MemoryWatermark(ctx, id, 0)
	if err != nil || mark.Tokens != 1 || mark.Estimated {
		t.Fatalf("%+v %v", mark, err)
	}
	next, err := store.MemoryWatermark(ctx, id, mark.Usage)
	if err != nil || next.Tokens != 0 {
		t.Fatalf("%+v %v", next, err)
	}
}

func TestCompactionTail(t *testing.T) {
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx := context.Background()
	session := store.Session()
	for _, text := range []string{"older", "recent exact content"} {
		if err := store.AppendMessage(ctx, session.ID, modelapi.Message{Role: "user", Content: text}); err != nil {
			t.Fatal(err)
		}
	}
	mark, err := store.MemoryWatermark(ctx, session.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := store.CompactionBoundary(ctx, session.ID, mark.Timeline, 1)
	if err != nil {
		t.Fatal(err)
	}
	messages, err := store.ContextMessages(ctx, session.ID, boundary, 8192, true, nil)
	if err != nil || len(messages) != 1 || messages[0].Content != "recent exact content" {
		t.Fatalf("tail=%+v err=%v", messages, err)
	}
	boundary, err = store.CompactionBoundary(ctx, session.ID, mark.Timeline, 8192)
	if err != nil || boundary != 0 {
		t.Fatalf("small conversation was compacted: %d %v", boundary, err)
	}
}

func TestMemoryTailSkipsOlderLargeResult(t *testing.T) {
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, id := context.Background(), store.Session().ID
	for _, pair := range []struct{ id, output string }{{"old", strings.Repeat("large listing\n", 3000)}, {"recent", "current observation"}} {
		call := toolapi.Call{ID: pair.id, Name: "execute_command", Arguments: json.RawMessage(`{"command":"cat source"}`)}
		for _, message := range []modelapi.Message{{Role: "assistant", Calls: []toolapi.Call{call}}, {Role: "tool", ToolName: call.Name, ToolCallID: call.ID, Content: pair.output}} {
			if err := store.AppendMessage(ctx, id, message); err != nil {
				t.Fatal(err)
			}
		}
	}
	mark, err := store.MemoryWatermark(ctx, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := store.CompactionBoundary(ctx, id, mark.Timeline, 1024)
	if err != nil || boundary != 2 {
		t.Fatalf("boundary=%d err=%v", boundary, err)
	}
	if err := store.InstallMemory(ctx, id, 0, compact.Memory{Revision: 1, Through: boundary, Markdown: "- Earlier listing observed"}); err != nil {
		t.Fatal(err)
	}
	tail, err := store.ContextMessages(ctx, id, boundary, 1024, true, nil)
	if err != nil || len(tail) != 2 || tail[0].Calls[0].ID != "recent" || tail[1].ToolCallID != "recent" {
		t.Fatalf("tail=%+v err=%v", tail, err)
	}
	original, err := store.ContextMessages(ctx, id, 0, 16*1024*1024, true, nil)
	if err != nil || len(original) != 4 || !strings.Contains(original[1].Content, "large listing") {
		t.Fatalf("original history lost: count=%d err=%v", len(original), err)
	}
}

func TestLargeMemoryRoundTrip(t *testing.T) {
	s, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	memo := compact.Memory{Revision: 1, Markdown: strings.Repeat("source <text>\n", 10000)}
	if err := s.InstallMemory(context.Background(), s.Session().ID, 0, memo); err != nil {
		t.Fatal(err)
	}
	got, err := s.Memory(context.Background(), s.Session().ID)
	if err != nil || got != memo {
		t.Fatalf("large summary changed: %v", err)
	}
}
