// Purpose: Verify context selection, size limits and read admission.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/storage/sqlite.
// Related: internal/storage/sqlite/context.go, internal/storage/sqlite/timeline.go, internal/storage/sqlite/memory.go.
package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/compact"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestContextMessagesAfterTimelineAndBudget(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	session := s.Session()
	if err := s.AppendMessage(ctx, session.ID, modelapi.Message{Role: "user", Content: "already compacted"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEvent(ctx, session.ID, runrecord.Event{Kind: "compaction", Text: "summary committed"}); err != nil {
		t.Fatal(err)
	}
	records, _, err := s.Timeline(ctx, session.ID, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	through := records[len(records)-1].Sequence
	call := toolapi.Call{ID: "call", Name: "inspect_fixture", Arguments: json.RawMessage(`{"path":"README.md"}`)}
	for _, m := range []modelapi.Message{{Role: "user", Content: "new goal"}, {Role: "assistant", Calls: []toolapi.Call{call}}, {Role: "tool", ToolCallID: "call", ToolName: "inspect_fixture", Content: `{"content":"exact output"}`}} {
		if err := s.AppendMessage(ctx, session.ID, m); err != nil {
			t.Fatal(err)
		}
	}
	messages, err := s.ContextMessages(ctx, session.ID, through, 4096, true, nil)
	if err != nil || len(messages) != 3 || messages[0].Content != "new goal" || messages[1].Calls[0].Name != "inspect_fixture" || messages[2].Content != `{"content":"exact output"}` {
		t.Fatalf("tail: %+v %v", messages, err)
	}
	all, err := s.ContextMessages(ctx, session.ID, 0, 4096, true, nil)
	if err != nil || len(all) != 4 || all[0].Content != "already compacted" {
		t.Fatalf("all: %+v %v", all, err)
	}
	partial, err := s.ContextMessages(ctx, session.ID, 0, 1, true, nil)
	if err == nil || len(partial) != 0 {
		t.Fatal("over-budget context silently returned incomplete history")
	}
}

func TestCurrentContextIncludesTrailingResults(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()
	id := store.Session().ID
	if err := store.AddContextTokens(ctx, id, compact.TokenCount{Amount: 100, Kind: "request"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendMessage(ctx, id, modelapi.Message{Role: "tool", ToolCallID: "read", ToolName: "execute_command", Content: strings.Repeat("x", 300)}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		mark, err := store.MemoryWatermark(ctx, id, 0)
		if err != nil || mark.Tokens != 200 || !mark.Estimated {
			t.Fatalf("context=%+v err=%v", mark, err)
		}
	}
}

func TestContextAdmissionPrecedesHydration(t *testing.T) {
	s := testStore(t)
	if err := s.AppendMessage(t.Context(), s.Session().ID, modelapi.Message{Role: "user", Content: strings.Repeat("payload", 20<<10)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("UPDATE payloads SET body=x'00'"); err != nil {
		t.Fatal(err)
	}
	denied := errors.New("context memory admission denied")
	reserved := 0
	values, err := s.ContextMessages(t.Context(), s.Session().ID, 0, 1<<20, true, func(bytes int) error { reserved = bytes; return denied })
	if !errors.Is(err, denied) || len(values) != 0 || reserved < 100<<10 {
		t.Fatal("payload restoration preceded admission", len(values), reserved, err)
	}
}
