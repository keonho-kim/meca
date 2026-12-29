// Purpose: Verify journal preparation, atomic commits and rollback metadata.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/storage/sqlite.
// Related: internal/storage/sqlite/commit.go, internal/storage/sqlite/messages.go, internal/storage/sqlite/events.go.
package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func TestCommitAtomicAndOrdered(t *testing.T) {
	s := testStore(t)
	id := s.Session().ID
	ctx := context.Background()
	m := modelapi.Message{Role: "user", Content: "grouped request"}
	e := runrecord.Event{Kind: "thinking", Thinking: "observed"}
	invalid := runrecord.Event{Kind: "usage"}
	if err := s.Commit(ctx, id, []runrecord.Entry{{Message: &m}, {Event: &invalid}}); err == nil {
		t.Fatal("invalid group committed")
	}
	if rows, _, err := s.Timeline(ctx, id, 0, 100); err != nil || len(rows) != 0 {
		t.Fatalf("partial group: %v %v", rows, err)
	}
	if err := s.Commit(ctx, id, []runrecord.Entry{{Message: &m}, {Event: &e}}); err != nil {
		t.Fatal(err)
	}
	rows, _, err := s.Timeline(ctx, id, 0, 100)
	if err != nil || len(rows) != 2 || rows[0].Kind != "message" || rows[1].Kind != "event" {
		t.Fatalf("order: %+v %v", rows, err)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.Commit(ctx, id, []runrecord.Entry{{Message: &m}}); err == nil {
		t.Fatal("cancelled commit succeeded")
	}
}

func TestCommitContextPreservesFirstRequestAndRollbackMetadata(t *testing.T) {
	s := testStore(t)
	ctx, id := context.Background(), s.Session().ID
	first := modelapi.Message{Role: "user", Content: "first request"}
	second := modelapi.Message{Role: "user", Content: "second request"}
	if err := s.CommitContext(ctx, id, []runrecord.Entry{{Message: &first}, {Message: &second}}, 10); err != nil {
		t.Fatal(err)
	}
	var summary, updated string
	var cursor int64
	read := func() {
		t.Helper()
		if err := s.db.QueryRowContext(ctx, "SELECT summary,updated_at,context_cursor FROM sessions WHERE id=?", id).Scan(&summary, &updated, &cursor); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if summary != "first request" || cursor != 10 {
		t.Fatal("first request or cursor lost", summary, cursor)
	}
	previous := updated
	invalid := runrecord.Event{Kind: "usage"}
	if err := s.CommitContext(ctx, id, []runrecord.Entry{{Message: &second}, {Event: &invalid}}, 20); err == nil {
		t.Fatal("invalid group committed")
	}
	read()
	if summary != "first request" || cursor != 10 || updated != previous {
		t.Fatal("failed group changed session metadata")
	}
}

func TestJournalPreparationRejectsInvalidGroupBeforeWriterAdmission(t *testing.T) {
	s := testStore(t)
	tx, err := s.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	message := modelapi.Message{Role: "user", Content: "valid request"}
	invalid := runrecord.Event{Kind: "usage"}
	err = s.Commit(ctx, s.Session().ID, []runrecord.Entry{{Message: &message}, {Event: &invalid}})
	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("invalid group waited for the reserved writer", err)
	}
}
