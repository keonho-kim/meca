// Purpose: Verify keepalives cannot extend generation stalls and consumers do not spend network wait time.
// Pattern: Watchdog lifecycle tests with virtual time.
// Usage: go test -race ./internal/provider/transport -run TestContentWatch.
// Related: internal/provider/transport/content_watch.go.
package transport

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/keonho-kim/meca/internal/runtime/admission"
)

func TestContentWatchRequiresMeaningfulProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		watch := WatchContent(t.Context(), time.Second)
		defer watch.Close()
		for range 4 {
			time.Sleep(200 * time.Millisecond)
		}
		if watch.Context().Err() != nil {
			t.Fatal("watch expired early")
		}
		watch.Activity()
		time.Sleep(900 * time.Millisecond)
		if watch.Context().Err() != nil {
			t.Fatal("real progress did not extend the window")
		}
		time.Sleep(101 * time.Millisecond)
		synctest.Wait()
		if context.Cause(watch.Context()) == nil {
			t.Fatal("connection without content progress stayed alive")
		}
	})
}

func TestContentWatchPausesOwnedConsumerWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		watch := WatchContent(t.Context(), time.Second)
		defer watch.Close()
		time.Sleep(500 * time.Millisecond)
		if err := watch.Consume(func() error { time.Sleep(10 * time.Second); return nil }); err != nil {
			t.Fatal(err)
		}
		if watch.Context().Err() != nil {
			t.Fatal("consumer work consumed provider wait budget")
		}
		time.Sleep(501 * time.Millisecond)
		synctest.Wait()
		if watch.Context().Err() == nil {
			t.Fatal("pause reset a non-progress event's whole window")
		}
	})
}

func TestCooldownExcludesLocalWaitingFromGeneration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("", "")
		defer c.Close()
		held := true
		ctx := admission.WithModel(t.Context(), func() { held = false }, func(ctx context.Context) error {
			if held {
				t.Fatal("the cooldown retained model capacity")
			}
			time.Sleep(2 * time.Second) // Another generation used the slot.
			held = true
			return ctx.Err()
		})
		watch := WatchContent(ctx, time.Second)
		defer watch.Close()
		req, err := c.NewRequest(watch.Context(), "POST", "https://cooldown.invalid", nil)
		if err != nil {
			t.Fatal(err)
		}
		c.throttle(req, ParseError(429, nil, "60"))
		defer func() {
			overloads.Lock()
			delete(overloads.entries, c.throttleKey(req))
			overloads.Unlock()
		}()
		start := time.Now()
		if err := c.waitForProvider(req); err != nil || !held || time.Since(start) < time.Minute {
			t.Fatalf("provider admission %v held=%v elapsed=%s", err, held, time.Since(start))
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if watch.Context().Err() == nil {
			t.Fatal("generation idle detection did not restart")
		}
	})
}

func TestNestedConsumerWaitDoesNotResumeOuterClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		watch := WatchContent(t.Context(), time.Second)
		defer watch.Close()
		err := watch.Consume(func() error {
			if err := watch.Consume(func() error { watch.Activity(); return nil }); err != nil {
				return err
			}
			time.Sleep(2 * time.Second)
			synctest.Wait()
			return watch.Context().Err()
		})
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if watch.Context().Err() == nil {
			t.Fatal("stalled provider retained its window")
		}
	})
}
