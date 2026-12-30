// Purpose: Create an isolated single-session database for persistence behavior tests.
// Pattern: Test fixture.
// Usage: Use testSession for catalog operations or testStore for journal-only tests.
// Related: internal/storage/sqlite/catalog.go, internal/storage/sqlite/store_test.go.
package sqlite

import (
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
)

func testCatalog(t *testing.T) *Sessions {
	t.Helper()
	catalog, err := OpenSessions(filepath.Join(t.TempDir(), "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func testSession(t *testing.T) (*Sessions, *Store) {
	t.Helper()
	catalog := testCatalog(t)
	return catalog, createSession(t, catalog, t.TempDir())
}

func createSession(t *testing.T, catalog *Sessions, project string) *Store {
	t.Helper()
	store, err := catalog.Create(t.Context(), project, project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

func testStore(t *testing.T) *Store {
	t.Helper()
	_, store := testSession(t)
	return store
}

func testStage(t *testing.T) *blockStage {
	stage := new(blockStage)
	t.Cleanup(func() { stage.Close() })
	return stage
}

func seedMessages(t *testing.T, store *Store, messages []model.Message) {
	t.Helper()
	for i, message := range messages {
		if err := store.AppendMessage(t.Context(), store.Session().ID, message); err != nil {
			t.Fatalf("seed message %d (%s): %v", i+1, message.Role, err)
		}
	}
}
