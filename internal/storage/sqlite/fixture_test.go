// Purpose: Create an isolated single-session database for persistence behavior tests.
// Pattern: Test fixture.
// Usage: testStore closes on cleanup. Call newTestStore for explicit lifecycle tests.
// Related: internal/storage/sqlite/catalog.go, internal/storage/sqlite/store_test.go.
package sqlite

import (
	"context"
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) (*Store, error) {
	t.Helper()
	sessions, err := OpenSessions(filepath.Join(t.TempDir(), "sessions"))
	if err != nil {
		return nil, err
	}
	project := t.TempDir()
	return sessions.Create(context.Background(), project, project)
}

func testStore(t *testing.T) *Store {
	t.Helper()
	s, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func testStage(t *testing.T) *blockStage {
	stage := new(blockStage)
	t.Cleanup(func() { stage.Close() })
	return stage
}
