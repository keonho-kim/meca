// Purpose: Verify two terminal processes cannot own the same resumed session concurrently.
// Pattern: Repository lifecycle tests.
// Usage: go test ./internal/storage/sqlite -run TestSessionLease.
// Related: internal/storage/sqlite/locks_unix.go.
package sqlite

import (
	"path/filepath"
	"testing"
)

func TestSessionLease(t *testing.T) {
	sessions, err := OpenSessions(filepath.Join(t.TempDir(), "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	store, err := sessions.Create(t.Context(), project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.ClaimSession(); err != nil {
		t.Fatal(err)
	}
	id := store.Session().ID
	if concurrent, err := sessions.OpenWriter(t.Context(), project, id); err == nil {
		concurrent.Close()
		t.Fatal("second owner acquired active session")
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := sessions.OpenWriter(t.Context(), project, id)
	if err != nil {
		t.Fatal(err)
	}
	if err = next.Close(); err != nil {
		t.Fatal(err)
	}
	if err = sessions.DeleteConversation(t.Context(), project, id); err != nil {
		t.Fatal(err)
	}
}
