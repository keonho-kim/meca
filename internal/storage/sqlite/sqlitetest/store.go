// Purpose: Create a real project session with ownership scoped to a test.
// Pattern: Integration fixture for consumers of SQLite.
// Usage: Callers supply isolated directories and let the test close the store.
// Related: internal/storage/sqlite/catalog.go, internal/storage/sqlite/store.go.
package sqlitetest

import (
	"testing"

	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

// NewStore registers cleanup before returning the session to the caller.
func NewStore(t testing.TB, directory, project string) *sqlite.Store {
	t.Helper()
	catalog, err := sqlite.OpenSessions(directory)
	if err != nil {
		t.Fatal(err)
	}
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
