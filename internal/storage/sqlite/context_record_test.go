// Purpose: Verify direct local content projection preserves field selection, byte accounting and integrity.
// Pattern: SQLite payload and message projection contract test.
// Usage: go test ./internal/storage/sqlite -run 'TestLocalContentProjection|TestMemoryMessage'.
// Related: internal/storage/sqlite/context_record.go, internal/storage/sqlite/payload.go.
package sqlite

import (
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/storage/content"
)

func TestLocalContentProjectionMatchesRestoredSizeAndChecksIntegrity(t *testing.T) {
	ctx := t.Context()
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	text := strings.Repeat("한글 <>& \"quoted\" \\ line\n", 2048)
	if err := store.AppendMessage(ctx, store.Session().ID, modelapi.Message{Role: "assistant", Content: text, Reasoning: "internal note"}); err != nil {
		t.Fatal(err)
	}
	page, err := store.decisionPage(ctx, 0, 0, false)
	if err != nil || len(page) != 1 || len(page[0].refs) <= 2 {
		t.Fatalf("expected one stored message with a payload reference: %v", err)
	}
	record := page[0]
	for _, fields := range []map[string]bool{nil, {"role": true, "content": true}} {
		restored, err := store.unpackRecord(ctx, record, fields)
		if err != nil {
			t.Fatal(err)
		}
		wantReasoning := "internal note"
		if fields != nil {
			wantReasoning = ""
		}
		got, size, err := store.contextRecord(ctx, record, fields, nil)
		if err != nil || got.Content != text || got.Reasoning != wantReasoning || got.Role != "assistant" || size != len(restored) {
			t.Fatalf("local projection size=%d want=%d reason=%q error=%v", size, len(restored), got.Reasoning, err)
		}
	}
	for _, body := range []string{`{"role":"assistant"}`, `{"role":"assistant","content":"conflict"}`} {
		if _, _, err := store.contextRecord(ctx, storedRecord{body: []byte(body), refs: record.refs}, nil, nil); err == nil {
			t.Fatal("accepted an invalid local content placeholder")
		}
	}
	if _, err := store.db.ExecContext(ctx, "UPDATE payloads SET digest=zeroblob(length(digest))"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.contextRecord(ctx, record, nil, nil); err == nil {
		t.Fatal("accepted local content with a mismatched digest")
	}
}

func TestMemoryMessageSelectsAndRechecksRepeatedSpeech(t *testing.T) {
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx, id := t.Context(), store.session.ID
	text := `{"note":"` + strings.Repeat(`한글\n\"quoted\"`, 1<<16) + `"}`
	for _, m := range []modelapi.Message{
		{Role: "assistant", Incomplete: true, Content: text, Reasoning: strings.Repeat("private", 6000)},
		{Role: "user", Content: text},
	} {
		if err := store.AppendMessage(ctx, id, m); err != nil {
			t.Fatal(err)
		}
	}
	// Make only the smaller, unselected reasoning payload unreadable.
	if _, err := store.db.ExecContext(ctx, "UPDATE payloads SET body=x'00' WHERE raw_bytes<?", content.BlockThreshold); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ContextMessages(ctx, id, 0, 8<<20, false, nil); err == nil {
		t.Fatal("full restoration ignored damaged reasoning")
	}
	page, cursor, err := store.MemoryRecords(ctx, id, 0, 2)
	if err != nil || cursor != 2 || len(page) != 2 ||
		page[0].Role != "unfinished_assistant_draft" || page[1].Role != "user" ||
		page[0].Text != text || page[1].Text != text {
		t.Fatalf("unexpected speech projection: cursor=%d count=%d err=%v", cursor, len(page), err)
	}
	if _, err := store.db.ExecContext(ctx, "UPDATE messages SET body=json_set(body,'$.content','conflict') WHERE role='user'"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.MemoryRecords(ctx, id, 0, 2); err == nil {
		t.Fatal("reused speech without checking the second placeholder")
	}
	if _, err := store.db.ExecContext(ctx, "UPDATE payloads SET body=x'00'"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.MemoryRecords(ctx, id, 0, 1); err == nil {
		t.Fatal("new page reused previously verified speech")
	}
}
