// Purpose: Verify session listing, model settings and interrupted Tool Calls recover without replay.
// Pattern: Repository behavior tests.
// Usage: go test ./internal/storage/sqlite -run TestResume.
// Related: internal/agent/session/recovery/recovery.go, internal/storage/sqlite/selection.go.
package sqlite

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/session/recovery"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	modelconn "github.com/keonho-kim/meca/internal/provider/connection"
)

func TestResumeSettingsAndInterruptedTool(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	session := s.Session()
	for _, m := range []modelapi.Message{{Role: "user", Content: "fix"}, {Role: "assistant", Calls: []toolapi.Call{{ID: "pending", Name: "write_file", Arguments: json.RawMessage(`{"path":"file","content":"new"}`)}}}} {
		if err := s.AppendMessage(ctx, session.ID, m); err != nil {
			t.Fatal(err)
		}
	}
	connection, err := modelconn.New(modelconn.Ollama, "")
	if err != nil {
		t.Fatal(err)
	}
	on := true
	if err = s.SaveSelection(ctx, session.ID, modelconn.Selection{Connection: connection, Model: "qwen", Thinking: &on, Details: &modelconn.ModelInfo{ID: "qwen", Reasoning: &modelconn.Reasoning{On: true, Off: true}}}); err != nil {
		t.Fatal(err)
	}
	if err = recovery.Restore(ctx, s, session.ID); err != nil {
		t.Fatal(err)
	}
	if err = recovery.Restore(ctx, s, session.ID); err != nil {
		t.Fatal(err)
	}
	history, err := s.ContextMessages(ctx, session.ID, 0, 16*1024*1024, true, nil)
	if err != nil || len(history) != 3 || history[2].ToolCallID != "pending" {
		t.Fatalf("recovery: %+v %v", history, err)
	}
	catalog, err := OpenSessions(filepath.Dir(filepath.Dir(s.path)))
	if err != nil {
		t.Fatal(err)
	}
	list, err := catalog.Conversations(ctx, "")
	if err != nil || len(list) != 1 || list[0].Summary != "fix" {
		t.Fatalf("list: %+v %v", list, err)
	}
	selected, err := s.Selection(ctx, session.ID)
	if err != nil || selected.Thinking == nil || !*selected.Thinking {
		t.Fatalf("Thinking lost: %+v %v", selected, err)
	}
}

type interruptedCommit struct {
	*Store
	fail bool
}

func (s *interruptedCommit) Commit(ctx context.Context, session string, records []runrecord.Entry) error {
	if s.fail {
		invalid := runrecord.Event{Kind: "usage"}
		records = append(records, runrecord.Entry{Event: &invalid})
	}
	return s.Store.Commit(ctx, session, records)
}

func TestRecoveryCommitsRepliesAndEventsTogether(t *testing.T) {
	s := testStore(t)
	ctx, id := context.Background(), s.Session().ID
	call := toolapi.Call{ID: "pending", Name: "write_file", Arguments: json.RawMessage(`{"path":"file","content":"new"}`)}
	if err := s.AppendMessage(ctx, id, modelapi.Message{Role: "assistant", Calls: []toolapi.Call{call}}); err != nil {
		t.Fatal(err)
	}
	fault := &interruptedCommit{Store: s, fail: true}
	if err := recovery.Restore(ctx, fault, id); err == nil {
		t.Fatal("invalid recovery transaction committed")
	}
	if history, err := s.ContextMessages(ctx, id, 0, 16*1024*1024, true, nil); err != nil || len(history) != 1 {
		t.Fatalf("partial recovery reply remained: %+v %v", history, err)
	}
	fault.fail = false
	for range 2 {
		if err := recovery.Restore(ctx, fault, id); err != nil {
			t.Fatal(err)
		}
	}
	rows, _, err := s.Timeline(ctx, id, 0, 100)
	if err != nil || len(rows) != 1 || rows[0].Event.Kind != "tool_interrupted" {
		t.Fatalf("recovery duplicated or split outcomes: %+v %v", rows, err)
	}
	messages, err := s.ContextMessages(ctx, id, 0, 1<<20, true, nil)
	if err != nil || len(messages) != 2 || messages[1].ToolCallID != call.ID {
		t.Fatal("recovery lost its canonical native pair", err)
	}
}
