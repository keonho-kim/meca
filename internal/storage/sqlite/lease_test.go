// Purpose: Verify two terminal processes cannot own the same resumed session concurrently.
// Pattern: Repository lifecycle tests.
// Usage: go test ./internal/storage/sqlite -run TestSessionLease.
// Related: internal/storage/sqlite/locks.go.
package sqlite

import "testing"

func TestSessionLease(t *testing.T) {
	sessions, store := testSession(t)
	project := store.Session().ProjectRoot
	if err := store.ClaimSession(); err != nil {
		t.Fatal(err)
	}
	id := store.Session().ID
	if concurrent, err := sessions.OpenWriter(t.Context(), project, id); err == nil {
		concurrent.Close()
		t.Fatal("second owner acquired active session")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := sessions.OpenWriter(t.Context(), project, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
	if err := sessions.DeleteConversation(t.Context(), project, id); err != nil {
		t.Fatal(err)
	}
}
