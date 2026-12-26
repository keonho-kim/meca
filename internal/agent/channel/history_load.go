// Purpose: Share one cold read per distinct room selection until it finishes.
// Pattern: Request-owned in-flight lists with independently cancellable waiters.
// Usage: Identical reads join the synchronous caller. Different selections proceed independently.
// Related: internal/agent/channel/history.go, internal/agent/channel/message.go.
package channel

import (
	"context"
	"errors"
	"slices"
	"sync"
)

type pageKey struct {
	after, through int64
	budget         PageBudget
}
type historyLoad[T any] struct {
	pageKey
	next   *historyLoad[T]
	done   chan struct{}
	values []T
	err    error
}

// Call with mu held. The owner runs inline without a lock. Only a second
// simultaneous caller allocates a signal. No completed read is retained.
func joinPage[T any](ctx context.Context, mu *sync.Mutex, head **historyLoad[T], key pageKey, load func() ([]T, error)) (values []T, err error) {
	for {
		pending := *head
		for pending != nil && pending.pageKey != key {
			pending = pending.next
		}
		if pending == nil {
			break
		}
		if pending.done == nil {
			pending.done = make(chan struct{})
		}
		mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-pending.done:
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !errors.Is(pending.err, context.Canceled) && !errors.Is(pending.err, context.DeadlineExceeded) {
			return slices.Clone(pending.values), pending.err
		}
		mu.Lock()
	}
	p := &historyLoad[T]{pageKey: key, next: *head, err: context.Canceled}
	*head = p
	mu.Unlock()
	defer func() {
		mu.Lock()
		link := head
		for *link != p {
			link = &(*link).next
		}
		*link, p.next = p.next, nil
		if p.done != nil {
			close(p.done)
		}
		mu.Unlock()
		if p.done != nil {
			values = slices.Clone(values)
		}
	}()
	p.values, p.err = load()
	return p.values, p.err
}

// Select coalesces explicit timeline filters without building model context
// or caching a sparse selection as a contiguous history page.
func (h *History) Select(ctx context.Context, store Reader, after, through int64, budget PageBudget) ([]Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h.mu.Lock()
	return joinPage(ctx, &h.mu, &h.selecting, pageKey{after, through, budget}, func() ([]Message, error) { return store.TeamMessages(ctx, after, through, budget) })
}

// Read returns the timeline projection used by automatic inbox admission.
func (h *History) Read(ctx context.Context, store Reader, after, through int64, budget PageBudget) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h.mu.Lock()
	if values, ok := h.cached(after, through, budget); ok {
		h.mu.Unlock()
		return values, nil
	}
	oldAfter, oldThrough := h.after, h.through
	return joinPage(ctx, &h.mu, &h.loading, pageKey{after, through, budget}, func() ([]Entry, error) {
		messages, err := store.TeamMessages(ctx, after, through, budget)
		if err != nil {
			return nil, err
		}
		values := make([]Entry, len(messages))
		complete := !budget.Index && budget.Thread == 0
		for i, m := range messages {
			if budget.Notices && m.Discussion {
				m.Text = ""
				complete = false
			}
			values[i] = observePublic(m)
		}
		if complete {
			h.mu.Lock()
			if h.after == oldAfter && h.through == oldThrough && (h.through == 0 || after == h.through) {
				if h.count == 0 {
					h.reset(after)
				}
				for _, value := range values {
					h.add(value)
				}
			}
			h.mu.Unlock()
		}
		return values, nil
	})
}
