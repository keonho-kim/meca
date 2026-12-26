// Purpose: Verify stale wakeups never cause extra inference and active invitations never send another instruction.
// Pattern: Deterministic concurrency regression tests.
// Usage: go test -race ./internal/agent/team.
// Related: internal/agent/team/answer.go, internal/agent/team/membership.go.
package team

import (
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func TestAnswersHandOffBeforeOneReviewedReport(t *testing.T) {
	r := testRoom(t)
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	var final []runrecord.Event
	r.options.Emit = func(e runrecord.Event) error {
		if e.Final {
			final = append(final, e)
		}
		return nil
	}
	if again, err := a.AfterAnswer(r.ctx, "first finding"); err != nil || again {
		t.Fatal(again, err)
	}
	page, err := b.Members(r.ctx, "")
	if err != nil || len(page.Members) != 2 || page.Members[0].State != "complete" || page.Members[1].State != "working" {
		t.Fatalf("contribution state while cleanup is pending: %+v %v", page, err)
	}
	if again, err := b.AfterAnswer(r.ctx, "incomplete"); err != nil || !again {
		t.Fatal("accepted answer before handoff", err)
	}
	batch, err := b.Inbox(r.ctx)
	if err != nil || len(batch.Messages) == 0 || !strings.Contains(batch.Messages[0].Content, "first finding") {
		t.Fatal(batch, err)
	}
	b.BeginDecision()
	if again, err := b.AfterAnswer(r.ctx, "both findings"); err != nil || again {
		t.Fatal(again, err)
	}
	if len(final) != 1 || final[0].Text != "both findings" || r.result.Text != final[0].Text {
		t.Fatal(final, r.result)
	}
	page, err = b.Members(r.ctx, "")
	if err != nil || len(page.Members) != 2 || page.Members[1].State != "complete" || page.Members[1].Summary != final[0].Text {
		t.Fatalf("last peer contribution missing: %+v %v", page, err)
	}
}

func TestActiveInvitationDoesNotPublishOrRestart(t *testing.T) {
	r := testRoom(t)
	peer := &Peer{ID: "Hana", room: r}
	result, err := peer.AddMember(r.ctx, Invitation{Member: "Ren", Domain: "active-peer-work", Message: "Replace the active peer's work"})
	if err != nil || result["status"] != "already_working" || result["working"] != 2 {
		t.Fatalf("%+v %v", result, err)
	}
	messages, _, err := peer.ReadMessages(r.ctx, 0)
	if err != nil || len(messages) != 0 || len(r.active["Ren"].wake) != 0 {
		t.Fatal("active peer received another instruction")
	}
}

func TestOnlyReviewedDiscussionCanCoverFinalHandoff(t *testing.T) {
	for _, tc := range []struct {
		answer               string
		reviewed, reconsider bool
	}{
		{"Review passed", true, false},
		{"Review passed", false, true},
		{"Review failed", true, true},
	} {
		r := testRoom(t)
		a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
		if _, err := a.Discuss(r.ctx, "Review passed", 0, []string{b.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Inbox(r.ctx); err != nil {
			t.Fatal(err)
		}
		b.BeginDecision()
		if tc.reviewed {
			if msgs, _, err := b.Messages(r.ctx, 0, false, ""); err != nil || len(msgs) != 1 {
				t.Fatal(msgs, err)
			}
			b.BeginDecision()
		}
		if again, err := a.AfterAnswer(r.ctx, tc.answer); err != nil || again {
			t.Fatal(again, err)
		}
		batch, err := b.Inbox(r.ctx)
		if err != nil || batch.Reconsider != tc.reconsider || (len(batch.Messages) != 0) != tc.reconsider {
			t.Fatal(tc, batch, err)
		}
		if notes, _, err := b.ReadMessages(r.ctx, 0); err != nil || len(notes) != 2 || notes[1].Text != tc.answer {
			t.Fatal("handoff lost from public history", notes, err)
		}
		if again, err := b.AfterAnswer(r.ctx, "Combined findings"); err != nil || again != tc.reconsider {
			t.Fatal(tc, again, err)
		}
	}
}
func TestSlowDeliveryDoesNotHoldMembershipState(t *testing.T) {
	r := testRoom(t)
	entered, release := make(chan struct{}), make(chan struct{})
	r.options.Emit = func(event runrecord.Event) error { close(entered); <-release; return nil }
	done := make(chan error, 1)
	go func() { done <- (&Peer{ID: "Hana", room: r}).Emit(runrecord.Event{Kind: "stream", Text: "answer"}) }()
	<-entered
	if work := (&Peer{ID: "Ren", room: r}).ContextObservations(nil).Text; !strings.Contains(work, "Hana, Ren") {
		t.Fatal(work)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestPrivateReasoningNeverEntersSharedDelivery(t *testing.T) {
	r := testRoom(t)
	var delivered []runrecord.Event
	r.options.Emit = func(event runrecord.Event) error { delivered = append(delivered, event); return nil }
	peer := &Peer{ID: "Hana", room: r}
	for _, event := range []runrecord.Event{{Kind: "thinking", Thinking: "private"}, {Kind: "stream", Thinking: "private"}, {Kind: "stream", Text: "I will update server/routes.go.", Thinking: "private"}} {
		if err := peer.Emit(event); err != nil {
			t.Fatal(err)
		}
	}
	if len(delivered) != 1 || delivered[0].Thinking != "" || delivered[0].Text == "" {
		t.Fatalf("private data escaped to shared output: %+v", delivered)
	}
}

func TestConcurrentIdenticalAnswerStillChecksOtherMessages(t *testing.T) {
	for _, mention := range []bool{false, true} {
		r := testRoom(t)
		a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
		b.BeginDecision()
		if mention {
			if _, err := a.Discuss(r.ctx, "There is another issue", 0, []string{b.ID}); err != nil {
				t.Fatal(err)
			}
		}
		if again, err := a.AfterAnswer(r.ctx, "Both checks passed"); err != nil || again {
			t.Fatal(again, err)
		}
		batch, err := b.PollContext(r.ctx, "Both checks passed")
		if err != nil || batch.Reconsider != mention || len(batch.Messages) != 1 {
			t.Fatal("review disposition", batch, err)
		}
		if again, err := b.AfterAnswer(r.ctx, "Both checks passed"); err != nil || again != mention {
			t.Fatal("completion disposition", again, err)
		}
	}
}
