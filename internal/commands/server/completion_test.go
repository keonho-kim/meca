// Purpose: Verify request ownership during cancellation and completion.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/commands/server.
// Related: internal/commands/server/completion.go, internal/commands/server/lifecycle.go.
package server

import (
	"context"
	"errors"
	"testing"

	"github.com/keonho-kim/meca/internal/runtime/receipt"
)

func TestCompletionReadbackSurvivesCancellationWithoutReplaying(t *testing.T) {
	want := receipt.Task{ID: "task", Session: "session", Status: "answered", Persistence: receipt.PersistenceConfirmed}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	reads := 0
	s := &Service{options: Options{Ledger: &admissionLedger{lookup: func() (receipt.Task, error) { reads++; return want, nil }}}}
	writeErr := errors.New("commit acknowledgement lost")
	if err := s.confirmCompletion(ctx, want, writeErr); err != nil || reads != 1 {
		t.Fatal("durable completion was not confirmed by one read", reads, err)
	}
	for _, field := range []string{"status", "code", "persistence"} {
		actual := want
		switch field {
		case "status":
			actual.Status = "interrupted"
		case "code":
			actual.Code = "mismatched-code"
		case "persistence":
			actual.Persistence = receipt.PersistenceUncertain
		}
		s.options.Ledger = &admissionLedger{lookup: func() (receipt.Task, error) { return actual, nil }}
		if err := s.confirmCompletion(ctx, want, writeErr); !errors.Is(err, writeErr) {
			t.Fatal(field, "mismatched readback erased uncertainty", err)
		}
	}
}

func TestRegressionCanceledHandoffPreservesRunningSession(t *testing.T) {
	s := detailFixture(&detailHistory{}, nil)
	defer s.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	next := &Conversation{Close: func() error { return nil }}
	next.Runtime.Session.ID = "session_BBBBBBBBBBBBBBBBBBBBBBBBBB"
	closed := false
	next.Close = func() error { closed = true; return nil }
	s.conversations.jobs = map[string]*Conversation{next.Runtime.Session.ID: next}

	s.requests.register(&request{task: receipt.Task{ID: "running", Session: next.Runtime.Session.ID}, conversation: next})
	s.conversations.conversation.Close = func() error { cancel(); return nil }
	_, err := s.Select(ctx, next.Runtime.Session.ID, false)
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation was not reached", err)
	}
	if closed || s.conversations.jobs[next.Runtime.Session.ID] == nil {
		t.Fatalf("running session prematurely closed=%v; registry retained=%v; task still active=%v", closed, s.conversations.jobs[next.Runtime.Session.ID] != nil, s.requests.active["running"] != nil)
	}
}
