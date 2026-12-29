// Purpose: Create an isolated single-session database for persistence behavior tests.
// Pattern: Test fixture.
// Usage: Use testSession for catalog operations or testStore for journal-only tests.
// Related: internal/storage/sqlite/catalog.go, internal/storage/sqlite/store_test.go.
package sqlite

import (
	"path/filepath"
	"testing"
)

func testSession(t *testing.T) (*Sessions, *Store) {
	t.Helper()
	catalog, err := OpenSessions(filepath.Join(t.TempDir(), "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	store, err := catalog.Create(t.Context(), project, project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return catalog, store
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
