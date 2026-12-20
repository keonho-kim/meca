// Purpose: Wake idle team requests through explicit input notifications.
// Pattern: Virtual-time lifecycle regression tests.
// Usage: Team tests verify input delivery without polling timers or real model requests.
// Related: internal/agent/team/room.go, internal/agent/team/inbox.go, internal/agent/team/answer.go.
package team

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/keonho-kim/meca/internal/agent/run"
	"github.com/keonho-kim/meca/internal/agent/team/channel"
	"github.com/keonho-kim/meca/internal/agent/team/identity"
)

func TestTeamInputNotificationDeliversWhileAllWorkersAreIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ready := make(chan struct{}, 1)
		store := &memoryRoom{}
		var polls atomic.Int64
		pending := []string{}
		joined, done := make(chan struct{}, 2), make(chan error, 1)
		go func() {
			_, err := Run(ctx, Options{Store: store, Emit: quiet, SteeringReady: ready,
				PollSteering: func() []string { polls.Add(1); out := pending; pending = nil; return out },
				Execute: func(ctx context.Context, _ identity.Member, _ string, _ *Peer) (run.Result, error) {
					joined <- struct{}{}
					<-ctx.Done()
					return run.Result{}, ctx.Err()
				},
			}, "Initial request")
			done <- err
		}()
		<-joined
		<-joined
		synctest.Wait()
		time.Sleep(time.Second)
		if polls.Load() != 0 {
			t.Fatal("idle input was polled", polls.Load())
		}
		pending = []string{"A new user instruction"}
		ready <- struct{}{}
		synctest.Wait()
		values, _ := store.TeamMessages(ctx, 0, 0, channel.PublicPage(10))
		if len(values) != 2 || values[1].Text != "A new user instruction" || polls.Load() != 1 {
			t.Fatal("input notification lost or duplicated the instruction", values, polls.Load())
		}
		close(ready)
		synctest.Wait()
		count := polls.Load()
		time.Sleep(time.Second)
		if polls.Load() != count {
			t.Fatal("closed notification channel caused polling")
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	})
}
