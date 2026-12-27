// Purpose: Verify shared history reads, isolated cancellation and on-demand oversized entries.
// Pattern: Controlled concurrent repository tests.
// Usage: go test -race ./internal/agent/channel.
// Related: internal/agent/channel/history_load.go, internal/agent/channel/history.go.
package channel

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

type sharedLargeReader struct {
	calls            atomic.Int64
	entered, release chan struct{}
	body             string
}

func (r *sharedLargeReader) TeamMessages(ctx context.Context, _, _ int64, _ PageBudget) ([]Message, error) {
	if r.calls.Add(1) == 1 {
		close(r.entered)
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-r.release:
	}
	return []Message{{Sequence: 1, From: "Hana", Text: r.body}}, nil
}

func TestOversizedConcurrentReadSharesOnlyItsInflightBody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &sharedLargeReader{entered: make(chan struct{}), release: make(chan struct{}), body: strings.Repeat("x", historyBytes)}
		var h History
		type result struct {
			values []Entry
			err    error
		}
		out := make(chan result, 2)
		for range 2 {
			go func() { v, e := h.Read(t.Context(), r, 0, 1, PublicPage(1)); out <- result{v, e} }()
		}
		<-r.entered
		synctest.Wait()
		close(r.release)
		for range 2 {
			v := <-out
			if v.err != nil || len(v.values) != 1 || v.values[0].Message.Text != r.body {
				t.Fatal(v.err)
			}
		}
		if r.calls.Load() != 1 {
			t.Fatal("oversized body was copied or retained", r.calls.Load())
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := h.Read(ctx, r, 0, 1, PublicPage(1)); err != context.Canceled || r.calls.Load() != 1 {
			t.Fatal("cancelled read reached the repository", err)
		}
		if _, err := h.Read(t.Context(), r, 0, 1, PublicPage(1)); err != nil || r.calls.Load() != 2 {
			t.Fatal("completed oversized load was retained", err)
		}
	})
}

func TestSharedReadCancellation(t *testing.T) {
	for _, cancelOwner := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			r := &sharedLargeReader{entered: make(chan struct{}), release: make(chan struct{}), body: "text"}
			var h History
			read := func(ctx context.Context) <-chan error {
				done := make(chan error, 1)
				go func() { _, err := h.Read(ctx, r, 0, 1, PublicPage(1)); done <- err }()
				return done
			}
			ctx, cancel := context.WithCancel(t.Context())
			var stopped, live <-chan error
			want := int64(1)
			if cancelOwner {
				stopped = read(ctx)
				<-r.entered
				live = read(t.Context())
				want = 2 // The surviving waiter reloads the cancelled page.
			} else {
				live = read(t.Context())
				<-r.entered
				stopped = read(ctx)
			}
			synctest.Wait()
			cancel()
			if err := <-stopped; err != context.Canceled {
				t.Fatal(err)
			}
			close(r.release)
			if err := <-live; err != nil || r.calls.Load() != want {
				t.Fatal("cancellation affected the other reader", cancelOwner, err, r.calls.Load())
			}
		})
	}
}

func TestDistinctColdSelectionsProceedIndependently(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var h History
		r := &sharedLargeReader{entered: make(chan struct{}), release: make(chan struct{}), body: "message"}
		for _, filter := range []PageBudget{{}, {Notices: true}, {Thread: 1}, {Index: true}} {
			filter.Bytes, filter.Entries = PageBytes, 1
			for range 2 {
				go func() {
					var err error
					if filter.Index || filter.Thread != 0 {
						_, err = h.Select(t.Context(), r, 0, 1, filter)
					} else {
						_, err = h.Read(t.Context(), r, 0, 1, filter)
					}
					if err != nil {
						t.Error(err)
					}
				}()
			}
		}
		synctest.Wait()
		started := r.calls.Load()
		close(r.release)
		synctest.Wait()
		if started != 4 || r.calls.Load() != 4 {
			t.Fatal("unrelated selections stalled or repeated", started, r.calls.Load())
		}
	})
}
