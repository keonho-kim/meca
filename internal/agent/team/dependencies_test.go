// Purpose: Verify event-driven handoffs and deadlock prevention.
// Pattern: Controlled room integration using peer-facing operations.
// Usage: go test -race ./internal/agent/team.
// Related: internal/agent/team/dependencies.go, internal/agent/team/wait_target.go.
package team

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
)

func TestWorkWaitReleasesOnCancellationAndFailedHandoff(t *testing.T) {
	r := testRoom(t)
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	if empty, err := b.SetWork("No claim", nil, "", 0, WorkPlan{Finish: "ready"}); err != nil || empty.Sequence != 0 || b.WorkSequence() != 0 {
		t.Fatal("a peer without a claim must not create a handoff", empty, err)
	}
	first, err := a.SetWork("API", []string{"/p/api"}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	other, err := b.SetWork("Checks", []string{"/p/tests"}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	target, resume, err := a.Wait(0, "", "/p/tests", "")
	if target.Sequence != other.Sequence || target.Status != "waiting" || err != nil || resume == nil {
		t.Fatal(target, err)
	}
	if target, _, err := b.Wait(0, "Hana", "", ""); err != nil || target.Status != "blocked" {
		t.Fatal("cycle not explained", target)
	}
	if _, _, err = b.WaitFor([]int64{first.Sequence}); err == nil {
		t.Fatal("cyclic wait admitted")
	}
	ctx, cancel := context.WithCancel(r.ctx)
	cancel()
	if _, err = resume(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	_, resume, err = b.WaitFor([]int64{first.Sequence})
	if err != nil || resume == nil {
		t.Fatal("cancelled wait retained its dependency", err)
	}
	if _, err := a.SetWork("Blocked", nil, "", 0, WorkPlan{Finish: "failed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetWork("Blocked", nil, "", 0, WorkPlan{Finish: "failed"}); err != nil {
		t.Fatal("duplicate handoff failed", err)
	}
	if status, err := resume(r.ctx); err != nil || status != "failed" {
		t.Fatal(status, err)
	}
}

func TestActiveCommandOnlyBlocksSuspension(t *testing.T) {
	r := testRoom(t)
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	const command = "cmd_1"
	target, resume, err := a.Wait(0, b.ID, "", command)
	if err != nil || resume != nil || target.Status != "blocked" || !strings.Contains(target.Next, command) {
		t.Fatal("missing command recovery", target, err)
	}
	// A blocked wait must not leave a dependency that prevents the reverse wait.
	target, resume, err = b.Wait(0, a.ID, "", "")
	if err != nil || resume == nil || target.Status != "waiting" {
		t.Fatal("blocked wait created a cycle", target, err)
	}
	ctx, cancel := context.WithCancel(r.ctx)
	cancel()
	if _, err = resume(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := b.Discuss(r.ctx, "Question", 0, []string{a.ID}); err != nil {
		t.Fatal(err)
	}
	target, resume, err = a.Wait(0, b.ID, "", command)
	if err != nil || resume != nil || target.Status != "notified" {
		t.Fatal("feedback arrived during this decision", target, err)
	}
	if batch, err := a.Inbox(r.ctx); err != nil || len(batch.Messages) != 1 {
		t.Fatal("matching feedback was lost", batch, err)
	}
	a.BeginDecision()
	for _, status := range []string{"ready", "failed"} {
		work, err := b.SetWork("Check API", []string{"/p/api"}, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		target, resume, err = a.Wait(0, "", "/p/api", command)
		if err != nil || resume != nil || target.Status != "blocked" || target.Sequence != work.Sequence {
			t.Fatal("pending handoff", target, err)
		}
		if _, err := b.SetWork("Done", nil, "", 0, WorkPlan{Finish: status}); err != nil {
			t.Fatal(err)
		}
		target, resume, err = a.Wait(work.Sequence, "", "", command)
		if err != nil || resume != nil || target.Status != status || target.Sequence != work.Sequence {
			t.Fatal("settled handoff", target, err)
		}
	}
}

func TestWaitForUnclaimedPeerReceivesFeedbackAndFinalAnswer(t *testing.T) {
	synctest.Test(t, waitForUnclaimedPeer)
}

func waitForUnclaimedPeer(t *testing.T) {
	r := testRoom(t)
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	target, resume, err := a.Wait(0, b.ID, "", "")
	if err != nil || resume == nil || target.Status != "waiting" {
		t.Fatal(target, err)
	}
	if target, _, err := b.Wait(0, a.ID, "", ""); err != nil || target.Status != "blocked" {
		t.Fatal("mutual wait", target, err)
	}
	if _, err := b.Discuss(r.ctx, "Reviewing the contract", 0, []string{a.ID}); err != nil {
		t.Fatal(err)
	}
	if status, err := resume(r.ctx); err != nil || status != "notified" {
		t.Fatal(status, err)
	}
	if batch, err := a.Inbox(r.ctx); err != nil || len(batch.Messages) != 1 || !strings.Contains(batch.Messages[0].Content, "Reviewing the contract") {
		t.Fatal("missing explicitly awaited reply", batch, err)
	}
	a.BeginDecision()
	_, resume, err = a.Wait(0, b.ID, "", "")
	if err != nil || resume == nil {
		t.Fatal("cannot wait for another event", err)
	}
	done := make(chan string, 1)
	go func() {
		status, err := resume(r.ctx)
		if err != nil {
			t.Error(err)
		}
		done <- status
	}()
	synctest.Wait()
	select {
	case status := <-done:
		t.Fatal("replayed feedback already reviewed", status)
	default:
	}
	if again, err := b.AfterAnswer(r.ctx, "The contract is valid"); err != nil || again {
		t.Fatal(again, err)
	}
	if status := <-done; status != "notified" {
		t.Fatal(status)
	}
	if batch, err := a.Inbox(r.ctx); err != nil || !batch.Reconsider || len(batch.Messages) != 1 {
		t.Fatal(batch, err)
	}
}

func TestWorkProgressKeepsOriginalWaiters(t *testing.T) {
	r := testRoom(t)
	producer, consumer := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	first, err := producer.SetWork("Build API", []string{"/p/api"}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	_, resume, err := consumer.WaitFor([]int64{first.Sequence})
	if err != nil || resume == nil {
		t.Fatal("expected a pending dependency", err)
	}
	if _, err := producer.SetWork("Testing API", []string{"/p/api"}, "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := producer.SetWork("Ready", nil, "", 0, WorkPlan{Finish: "ready"}); err != nil {
		t.Fatal(err)
	}
	if status, err := resume(t.Context()); err != nil || status != "ready" {
		t.Fatal(status, err)
	}
}
