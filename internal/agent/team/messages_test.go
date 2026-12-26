// Purpose: Keep message selection, forwarding and waits scoped to the intended peer.
// Pattern: Three equal peers share an actual room journal and private notifications.
// Usage: go test -race ./internal/agent/team -run 'TestChat|TestNamedWait'
// Related: internal/agent/team/messages.go, internal/agent/team/thread.go.
package team

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/identity"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

func TestChatThreadAndForwardKeepTheirAuthors(t *testing.T) {
	r := testRoom(t)
	ctx := t.Context()
	dir := t.TempDir()
	catalog, err := sqlite.OpenSessions(dir)
	if err != nil {
		t.Fatal(err)
	}
	store, err := catalog.Create(ctx, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	r.options.Store = store
	r.reserve(identity.Member{ID: "Arjun"}, nil)
	a, b, c := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}, &Peer{ID: "Arjun", room: r}
	root, err := a.Discuss(ctx, "original observation", 0, []string{b.ID})
	if err != nil {
		t.Fatal(err)
	}
	other, err := c.Discuss(ctx, "unrelated", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	child, err := b.Discuss(ctx, "question", root, nil)
	if err != nil {
		t.Fatal(err)
	}
	nested, err := a.Discuss(ctx, "answer", child, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := b.Forward(ctx, root, 0, []string{c.ID})
	if err != nil {
		t.Fatal(err)
	}
	r.public = channel.History{} // Force the same reads as a restored room.
	if _, err = c.Inbox(ctx); err != nil {
		t.Fatal(err)
	}
	c.BeginDecision()
	if text := c.ContextObservations(nil).Text; strings.Contains(text, "original observation") || !strings.Contains(text, "unread") {
		t.Fatal(text)
	}
	fwd, _, err := c.Messages(ctx, 0, false, "")
	if err != nil || len(fwd) != 1 || fwd[0].Sequence != first || fwd[0].Text != "original observation" || fwd[0].From != b.ID || fwd[0].Note.ForwardAuthor != a.ID {
		t.Fatal("forward origin lost", fwd, err)
	}
	second, err := c.Forward(ctx, first, 0, []string{b.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Inbox(ctx); err != nil {
		t.Fatal(err)
	}
	index, _, err := b.Messages(ctx, 0, true, "")
	if err != nil || len(index) != 6 || index[2].Note.ReplyTo != root || index[5].Note.Forward != root {
		t.Fatal(index, err)
	}
	for _, entry := range index {
		if entry.Text != "" || len(entry.Images) > 0 {
			t.Fatal("index exposed a message body")
		}
	}
	thread, next, err := b.Thread(ctx, nested, "")
	if err != nil || next != "" || len(thread) != 3 || thread[0].Sequence != root || thread[1].Sequence != child || thread[2].Sequence != nested {
		t.Fatal("thread mixed unrelated activity", thread, next, err)
	}
	unread, _, err := b.Messages(ctx, 0, false, "")
	if err != nil || len(unread) != 2 || unread[0].Sequence != other || unread[1].Sequence != second || unread[1].Note.Forward != root || unread[1].Text != "original observation" {
		t.Fatal("forward chain or unread selection lost", unread, err)
	}
	if _, err = a.Forward(ctx, second+1, 0, []string{c.ID}); err == nil {
		t.Fatal("accepted missing source")
	}
	log, _, err := b.ReadMessages(ctx, 0)
	if err != nil || len(log) != 6 || strings.Contains(log[4].Text, "original observation") {
		t.Fatal("duplicated a forwarded body", log, err)
	}
}

func TestNamedWaitIgnoresConcurrentMentionsFromOtherPeers(t *testing.T) {
	r := testRoom(t)
	ctx := t.Context()
	r.reserve(identity.Member{ID: "Arjun"}, nil)
	a, b, c := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}, &Peer{ID: "Arjun", room: r}
	_, resume, err := a.Wait(0, b.ID, "", "")
	if err != nil || resume == nil {
		t.Fatal(err)
	}
	for _, p := range []*Peer{b, c} {
		if _, err = p.Discuss(ctx, p.ID+" response", 0, []string{a.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if status, err := resume(ctx); err != nil || status != "notified" {
		t.Fatal(status, err)
	}
	first, err := a.Inbox(ctx)
	if err != nil || len(first.Messages) != 1 || !strings.Contains(first.Messages[0].Content, "Ren response") {
		t.Fatal(first, err)
	}
	a.BeginDecision()
	if wait, again, err := a.Wait(0, c.ID, "", "cmd_active"); err != nil || again != nil || wait.Status != "notified" {
		t.Fatal("blocked despite pending reply", wait, err)
	}
	second, err := a.Inbox(ctx)
	if err != nil || len(second.Messages) != 1 || !strings.Contains(second.Messages[0].Content, "Arjun response") {
		t.Fatal(second, err)
	}
	if left, _, err := a.Messages(ctx, 0, false, ""); err != nil || len(left) != 0 {
		t.Fatal(left, err)
	}
}

func TestNamedWaitIgnoresReplyToSomeoneElseAndReleasesOnCancel(t *testing.T) {
	r := testRoom(t)
	r.reserve(identity.Member{ID: "Arjun"}, nil)
	a, b, c := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}, &Peer{ID: "Arjun", room: r}
	question, err := c.Discuss(r.ctx, "Ready for review?", 0, []string{b.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.SetWork("Review", []string{"/p/api"}, "", 0); err != nil {
		t.Fatal(err)
	}
	_, resume, err := a.Wait(0, b.ID, "", "")
	if err != nil || resume == nil {
		t.Fatal("cannot wait for reviewer", err)
	}
	if _, err := b.Discuss(r.ctx, "I can review", question, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(r.ctx)
	cancel()
	if state, err := resume(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("another peer's reply satisfied the wait", state, err)
	}
	if _, err := b.Inbox(r.ctx); err != nil {
		t.Fatal(err)
	}
	b.BeginDecision()
	if target, again, err := b.Wait(0, a.ID, "", ""); err != nil || again == nil || target.Status != "waiting" {
		t.Fatal("cancelled wait retained a dependency", target, err)
	} else if _, err := again(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestChatFailedDeliveryRestoresUnreadInOrder(t *testing.T) {
	r := testRoom(t)
	ctx := t.Context()
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	for _, text := range []string{"first", "second", "third"} {
		if _, err := a.Discuss(ctx, text, 0, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.Inbox(ctx); err != nil {
		t.Fatal(err)
	}
	b.BeginDecision()
	start := record.Event{Kind: "tool_started", Call: &tool.Call{Name: "codemode"}}
	if err := b.Emit(start); err != nil {
		t.Fatal(err)
	}
	if page, _, err := b.Messages(ctx, 2, false, ""); err != nil || len(page) != 1 || page[0].Text != "second" {
		t.Fatal(page, err)
	}
	if err := b.Emit(record.Event{Kind: "tool_failed", CodeStats: &record.CodeStats{}}); err != nil {
		t.Fatal(err)
	}
	if err := b.Emit(start); err != nil {
		t.Fatal(err)
	}
	page, _, err := b.Messages(ctx, 0, false, "")
	if err != nil || len(page) != 3 || page[0].Text != "first" || page[1].Text != "second" || page[2].Text != "third" {
		t.Fatal(page, err)
	}
	if err := b.Emit(record.Event{Kind: "tool_succeeded", CodeStats: &record.CodeStats{}}); err != nil {
		t.Fatal(err)
	}
	if page, _, err = b.Messages(ctx, 0, false, ""); err != nil || len(page) != 0 {
		t.Fatal("confirmed messages returned again", page, err)
	}
}
