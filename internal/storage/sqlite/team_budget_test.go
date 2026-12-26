// Purpose: Bound complete public projections without reducing accepted work declarations.
// Pattern: Temporary SQLite regression tests.
// Usage: Team receive and metadata lookup tests run without a model.
// Related: internal/storage/sqlite/team_messages.go, internal/storage/sqlite/team_metadata.go.
package sqlite

import (
	"context"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/channel"
	record "github.com/keonho-kim/meca/internal/agent/record"
)

func TestPublicPageCountsWorkMetadata(t *testing.T) {
	root, _ := teamStorage(t)
	ctx := context.Background()
	contract := strings.Repeat("x", 6<<20)
	for i := 0; i < 3; i++ {
		if _, err := root.AppendTeamMessage(ctx, channel.Message{From: "Hana", Text: "Work", Declaration: true, Note: &record.TeamNote{Work: &record.TeamWork{Paths: []string{"src"}, Contract: contract, Revision: uint64(i + 1)}}}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := root.TeamMessages(ctx, 0, 0, channel.PublicPage(100))
	if err != nil || len(page) != 2 {
		t.Fatalf("page=%d err=%v", len(page), err)
	}
	size := 0
	for _, m := range page {
		size += len(m.Context().Content)
	}
	if size > 16<<20 {
		t.Fatalf("metadata escaped page budget: %d", size)
	}
	rest, err := root.TeamMessages(ctx, page[len(page)-1].Sequence, 0, channel.PublicPage(100))
	if err != nil || len(rest) != 1 {
		t.Fatal("page boundary lost remaining work", err)
	}
}

func TestPublicMetadataDoesNotHydrateBodies(t *testing.T) {
	root, _ := teamStorage(t)
	ctx := context.Background()
	value, err := root.AppendTeamMessage(ctx, channel.Message{From: "Hana", Text: strings.Repeat("x", 1<<20), Discussion: true, Note: &record.TeamNote{Mentions: []string{"Ren"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = root.AppendTeamMessage(ctx, channel.Message{From: "user", Text: "change direction"}); err != nil {
		t.Fatal(err)
	}
	var history channel.History
	notices := channel.PageBudget{Entries: 2, Bytes: 1024, Notices: true}
	page, err := history.Read(ctx, root, 0, value.Sequence, notices)
	if err != nil || len(page) != 1 || page[0].Message.Text != "" || page[0].Context.Content != "" {
		t.Fatal("discussion body leaked into notice", err)
	}
	original, err := history.Read(ctx, root, 0, value.Sequence, channel.PublicPage(1))
	if err != nil || len(original) != 1 || original[0].Message.Text != value.Text {
		t.Fatal("notice hid the explicit read", err)
	}
	if _, err = root.db.Exec("DELETE FROM payload_blocks; DELETE FROM payloads"); err != nil {
		t.Fatal(err)
	}
	messages, err := root.TeamMessages(ctx, 0, 0, notices)
	if err != nil || len(messages) != 2 || messages[0].Text != "" || !messages[0].Attention("Ren") || messages[0].Attention("Mina") || messages[1].Text != "change direction" {
		t.Fatal("notice missed routing or blocked a later instruction", err)
	}
	meta, err := root.TeamMessageMetadata(ctx, value.Sequence)
	if err != nil || meta.From != "Hana" || meta.Kind != "team_discussion" || meta.Bytes < 1<<20 {
		t.Fatal(meta, err)
	}
	budget := channel.PageBudget{Entries: 1, Bytes: 32}
	if page, err := root.TeamMessages(ctx, 0, value.Sequence, budget); err != nil || len(page) != 0 {
		t.Fatalf("out-of-budget read touched a missing body: %v %v", page, err)
	}
	if _, err = root.TeamMessages(ctx, 0, value.Sequence, channel.PublicPage(1)); err == nil {
		t.Fatal("fixture must require body hydration")
	}
}

func TestTeamNoticeAdvancesCursorWithoutPrivateMessage(t *testing.T) {
	root, child := teamStorage(t)
	ctx, id := t.Context(), child.Session().ID
	note, err := root.AppendTeamMessage(ctx, channel.Message{From: "Hana", Text: "공개 메시지", Discussion: true})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := root.AppendTeamMessage(ctx, channel.Message{From: "Ren", Text: "답장", Discussion: true,
		Note: &record.TeamNote{ReplyTo: note.Sequence, ReplyAuthor: note.From}})
	if err != nil {
		t.Fatal(err)
	}
	selection := channel.PublicPage(2)
	selection.Notices = true
	page, err := root.TeamMessages(ctx, 0, reply.Sequence, selection)
	if err != nil || len(page) != 2 || page[0].Text != "" || page[1].Text != "" ||
		page[0].Sequence != note.Sequence || page[0].From != note.From || !page[0].Discussion ||
		page[1].Note == nil || page[1].Note.ReplyTo != note.Sequence || page[1].Note.ReplyAuthor != note.From {
		t.Fatal("public or reply notice lost routing", err)
	}
	if err := child.CommitContext(ctx, id, nil, page[1].Sequence); err != nil {
		t.Fatal(err)
	}
	if cursor, err := child.ContextCursor(ctx, id); err != nil || cursor != reply.Sequence {
		t.Fatal("notice cursor did not advance", cursor, err)
	}
	if messages, err := child.ContextMessages(ctx, id, 0, channel.PageBytes, false, nil); err != nil || len(messages) != 0 {
		t.Fatal("chat leaked into private context", err)
	}
}

func TestTeamThreadResolvesRepliesWithoutOpeningOtherMessages(t *testing.T) {
	store, _ := teamStorage(t)
	ctx := t.Context()
	var history channel.History
	var previous int64
	post := func(text string, note *record.TeamNote) int64 {
		t.Helper()
		m, err := store.AppendTeamMessage(ctx, channel.Message{From: "Hana", Text: text, Discussion: true, Note: note})
		if err != nil {
			t.Fatal(err)
		}
		history.Append(m, previous)
		previous = m.Sequence
		return previous
	}
	reply := func(parent int64) int64 {
		return post("reply", &record.TeamNote{ReplyTo: parent, ReplyAuthor: "Hana"})
	}
	root := post("contract", nil)
	other := post(strings.Repeat("x", 1<<20), nil)
	first := reply(root)
	reply(other)
	nested := reply(first)
	forwarded := post("FYI", &record.TeamNote{Forward: nested, ForwardAuthor: "Hana"})
	last := reply(root)
	if _, err := store.db.Exec("DELETE FROM payload_blocks; DELETE FROM payloads"); err != nil {
		t.Fatal(err)
	}
	for _, origin := range []int64{root, nested} {
		selection := channel.PublicPage(2)
		selection.Thread = origin
		page, err := store.TeamMessages(ctx, 0, last, selection)
		if err != nil || len(page) != 2 || page[0].Sequence != root || page[0].Text != "contract" || page[1].Sequence != first || !page[1].MoreReplies {
			t.Fatal("thread missed the root or followed another conversation", err)
		}
		page, err = store.TeamMessages(ctx, first, last, selection)
		if err != nil || len(page) != 2 || page[0].Sequence != nested || page[1].Sequence != last || page[1].MoreReplies {
			t.Fatal("nested reply or sibling lost across pages", err)
		}
	}
	cached, ok := history.Metadata(forwarded)
	saved, err := store.TeamMessageMetadata(ctx, forwarded)
	if err != nil || !ok || saved.Forward != nested || cached.Forward != saved.Forward {
		t.Fatal("forward reference lost", err)
	}
}
