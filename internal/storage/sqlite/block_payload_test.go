// Purpose: Verify selected block integrity, complete restoration and bounded explicit migration of large originals.
// Pattern: Temporary database contract tests.
// Usage: go test ./internal/storage/sqlite -run 'TestBlocked|TestBlockMigration'.
// Related: internal/storage/sqlite/payload_blocks.go, internal/storage/sqlite/migration_blocks.go.
package sqlite

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func TestBlockedPassageVerifiesSelectedBlocksAndWholeRestoreChecksAll(t *testing.T) {
	s := testStore(t)
	text := strings.Repeat("x", 2<<20) + " original conclusion"
	if err := s.AppendMessage(t.Context(), s.session.ID, model.Message{Role: "user", Content: text}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(t.Context(), "UPDATE payload_blocks SET body=zeroblob(length(body)) WHERE ordinal=0"); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := s.db.QueryRowContext(t.Context(), "SELECT CAST(id AS TEXT) FROM payloads WHERE codec=?", blockedPayloadCodec).Scan(&id); err != nil {
		t.Fatal(err)
	}
	payload, err := s.blockMetadata(t.Context(), id, nil)
	if err != nil {
		t.Fatal(err)
	}
	selected := make([]byte, len("original conclusion"))
	if _, err := payload.readAt(t.Context(), selected, int64(len(text)-len(selected)), false); err != nil || string(selected) != "original conclusion" {
		t.Fatal("valid selected block unreadable", err)
	}
	if _, err := payload.readAt(t.Context(), selected, 0, false); err == nil {
		t.Fatal("corrupt selected block accepted")
	}
	if _, err := s.ContextMessages(t.Context(), s.session.ID, 0, 4<<20, false, nil); err == nil {
		t.Fatal("whole restoration skipped an invalid block")
	}
}

func TestBlockedOriginalStreamsWithoutCompleteHydration(t *testing.T) {
	s := testStore(t)
	text := "한글 " + strings.Repeat("original text ", 150000)
	if err := s.AppendMessage(t.Context(), s.session.ID, model.Message{Role: "user", Content: text}); err != nil {
		t.Fatal(err)
	}
	var reserved int
	original, ok, err := s.OpenOriginal(t.Context(), history.OriginalSource{HistorySequence: 1, Field: history.OriginalText}, func(n int) error { reserved = max(reserved, n); return nil })
	if err != nil || !ok {
		t.Fatal("indexed original unavailable", err)
	}
	defer original.Close()
	var restored strings.Builder
	if err := original.Stream(t.Context(), func(body []byte) error { _, err := restored.Write(body); return err }); err != nil {
		t.Fatal(err)
	}
	if restored.String() != text || reserved >= 1<<20 {
		t.Fatal("original changed or reserved its complete body", reserved)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := original.Stream(ctx, func([]byte) error { return nil }); err == nil {
		t.Fatal("canceled original read completed")
	}
}

func TestBlockMigrationStreamsWithinSmallPayloadHeadroom(t *testing.T) {
	s := testStore(t)
	text := strings.Repeat("x", 8<<20) + " preserved migration conclusion"
	if err := s.AppendMessage(t.Context(), s.session.ID, model.Message{Role: "user", Content: text}); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	packed, err := s.codec.Encode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(t.Context(), "DELETE FROM payload_blocks; UPDATE payloads SET codec=2,body=?; DROP TABLE payload_blocks; DELETE FROM schema_revisions WHERE revision='29.payload_blocks'", packed); err != nil {
		t.Fatal(err)
	}
	id, path, project := s.session.ID, s.path, s.session.ProjectRoot
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	occupied := processmemory.NewPayloadLease()
	if err := occupied.Resize(int(processmemory.PayloadBytes) - (8 << 20)); err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	directory := filepath.Dir(filepath.Dir(path))
	result, err := migrateSessions(t.Context(), directory)
	occupied.Close()
	if err != nil || result.Migrated != 1 {
		t.Fatal("migration required a whole original reservation", result, err)
	}
	catalog, err := OpenSessions(directory)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := catalog.Open(t.Context(), project, id)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.ContextMessages(t.Context(), id, 0, 16<<20, false, nil)
	if err != nil || len(got) != 1 || got[0].Content != text {
		t.Fatal("migration changed the accepted original", err)
	}
	var blocks int
	if err := reopened.db.QueryRowContext(t.Context(), "SELECT count(*) FROM payload_blocks").Scan(&blocks); err != nil || blocks < 2 {
		t.Fatal("migration did not publish indexed blocks", blocks, err)
	}
	if result, err := migrateSessions(t.Context(), directory); err != nil || result.Migrated != 0 {
		t.Fatal("completed migration replayed", result, err)
	}
}
