// Purpose: Verify private session history survives database restart and supports bounded reads.
// Pattern: Integration tests using temporary storage.
// Usage: go test ./internal/storage/sqlite.
// Related: internal/storage/sqlite/store.go, internal/storage/sqlite/session.go, internal/storage/sqlite/runs.go.

package sqlite

import (
	"bytes"
	"context"
	"os"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/filemeta"
)

func TestSessionHistorySurvivesRestart(t *testing.T) {
	ctx := context.Background()
	catalog, store := testSession(t)
	session := store.Session()
	path := store.path
	if err := store.AppendMessage(ctx, session.ID, modelapi.Message{Role: "user", Content: "Fix auth"}); err != nil {
		t.Fatal(err)
	}
	state := []byte(`[{"type":"reasoning.encrypted","data":"opaque","format":"anthropic-claude-v1"}]`)
	if err := store.AppendMessage(ctx, session.ID, modelapi.Message{Role: "assistant", Content: "done", ProviderID: "provider", ModelID: "model", ReasoningState: state}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := catalog.Open(ctx, session.ProjectRoot, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	restored := store.Session()
	if restored.ID != session.ID {
		t.Fatalf("restored session %s, want %s", restored.ID, session.ID)
	}
	history, err := store.ContextMessages(ctx, session.ID, 0, 16*1024*1024, true, nil)
	if err != nil || len(history) != 2 || history[0].Content != "Fix auth" || history[1].Content != "done" ||
		!bytes.Equal(history[1].ReasoningState, state) || history[1].ProviderID != "provider" || history[1].ModelID != "model" {
		t.Fatalf("history: %+v, %v", history, err)
	}
	info, err := os.Stat(path)
	if err != nil || !filemeta.Private(path, info) {
		t.Fatalf("database permissions: %v, %v", info, err)
	}
	other, err := catalog.Create(ctx, t.TempDir(), "other")
	if err != nil {
		t.Fatal(err)
	}
	if other.Session().ID == session.ID {
		t.Fatal("different projects shared one session")
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestInputHistoryIsBounded(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	session := store.Session()
	for _, text := range []string{"one", "two", "three"} {
		if err := store.AppendMessage(ctx, session.ID, modelapi.Message{Role: "user", Content: text}); err != nil {
			t.Fatal(err)
		}
	}
	history, err := store.RecentInputs(ctx, session.ID, 2)
	if err != nil || len(history) != 2 || history[0] != "two" || history[1] != "three" {
		t.Fatalf("bounded history: %+v, %v", history, err)
	}
}
