// Purpose: Preserve writer ownership while an idle conversation is still closing.
// Pattern: Deterministic resource-handoff and cancellation regressions.
// Usage: go test -race ./internal/commands/server -run TestSessionRetirement.
// Related: internal/commands/server/job.go, internal/commands/server/delete.go.
package server

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
)

func TestSessionRetirement(t *testing.T) {
	for _, scenario := range []struct {
		name       string
		deleting   bool
		cancelWait bool
	}{
		{name: "start/finish"},
		{name: "start/cancel", cancelWait: true},
		{name: "delete/finish", deleting: true},
		{name: "delete/cancel", deleting: true, cancelWait: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := detailFixture(&detailHistory{}, nil)
				defer s.Close()
				s.options.Ledger = &admissionLedger{lookup: func() (receipt.Task, error) {
					return receipt.Task{}, receipt.ErrTaskNotFound
				}}
				id := "session_BBBBBBBBBBBBBBBBBBBBBBBBBB"
				entered, release, closed := make(chan struct{}), make(chan struct{}), make(chan struct{})
				releaseOld := sync.OnceFunc(func() { close(release) })
				defer releaseOld()
				old := &Conversation{History: &detailHistory{}, Close: func() error {
					close(entered)
					<-release
					close(closed)
					return nil
				}}
				old.Runtime.Session.ID = id
				s.conversations.jobs = map[string]*Conversation{id: old}
				s.mu.Lock()
				retired := s.idleJobs(s.conversations.conversation)
				s.mu.Unlock()
				cleanup := make(chan error, 1)
				go func() { cleanup <- s.closeReadersAndConversation(retired[0]) }()
				<-entered
				calls := 0
				prepared := errors.New("writer handoff reached storage")
				storage := func() error {
					calls++
					select {
					case <-closed:
					default:
						return errors.New("storage reached before the previous lease was released")
					}
					return prepared
				}
				s.options.Open = func(context.Context, string, bool, config.Config) (*Conversation, error) {
					return nil, storage()
				}
				s.options.Delete = func(context.Context, string) error {
					return storage()
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				result := make(chan error, 1)
				go func() {
					if scenario.deleting {
						result <- s.DeleteSession(ctx, id)
						return
					}
					_, err := s.Start(ctx, id, "follow-up", "captured request")
					result <- err
				}()
				synctest.Wait()
				if calls != 0 {
					releaseOld()
					<-cleanup
					t.Fatal("operation reached storage while the previous writer was closing")
				}
				if scenario.cancelWait {
					cancel()
					if err := <-result; !errors.Is(err, context.Canceled) {
						t.Fatalf("waiting request ignored cancellation: %v", err)
					}
					if calls != 0 {
						t.Error("canceled operation reached storage")
					}
					releaseOld()
				} else {
					releaseOld()
					if err := <-result; !errors.Is(err, prepared) {
						t.Fatal(err)
					}
					if calls != 1 {
						t.Fatalf("storage reached %d times", calls)
					}
				}
				if err := <-cleanup; err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}
