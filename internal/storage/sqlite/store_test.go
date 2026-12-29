// Purpose: Verify private session history survives database restart and supports bounded reads.
// Pattern: Integration tests using temporary storage.
// Usage: go test ./internal/storage/sqlite.
// Related: internal/storage/sqlite/store.go, internal/storage/sqlite/session.go, internal/storage/sqlite/runs.go.

package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/filemeta"
)

func TestSessionHistorySurvivesRestart(t *testing.T) {
	ctx := context.Background()
	catalog, err := OpenSessions(filepath.Join(t.TempDir(), "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	store, err := catalog.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	session := store.Session()
	path := store.path
	if err := store.AppendMessage(ctx, session.ID, modelapi.Message{Role: "user", Content: "Fix auth"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = catalog.Open(ctx, project, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	restored := store.Session()
	if err != nil || restored.ID != session.ID {
		t.Fatalf("session: %+v, %v", restored, err)
	}
	history, err := store.ContextMessages(ctx, session.ID, 0, 16*1024*1024, true, nil)
	if err != nil || len(history) != 1 || history[0].Content != "Fix auth" {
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
