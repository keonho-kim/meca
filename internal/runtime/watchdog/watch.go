// Purpose: Own an operation idle timer and cancellation cause across pauses.
// Pattern: Synchronized deadline, paused across nested local work.
// Usage: Network reads get a fresh window. Content waits resume the unspent interval.
// Related: internal/provider/transport/idle.go, internal/provider/transport/content_watch.go, internal/mcp/admission.go.
package watchdog

import (
	"context"
	"sync"
	"time"
)

type Watch struct {
	mu                  sync.Mutex
	ctx                 context.Context
	cancel              context.CancelCauseFunc
	timeout             func() error
	timer               *time.Timer
	deadline            time.Time
	interval, remaining time.Duration
	paused              int
	closed              bool
}

func New(parent context.Context, interval time.Duration, timeout func() error) *Watch {
	ctx, cancel := context.WithCancelCause(parent)
	w := &Watch{ctx: ctx, cancel: cancel, timeout: timeout, interval: interval, remaining: interval, deadline: time.Now().Add(interval)}
	w.mu.Lock()
	w.timer = time.AfterFunc(interval, w.expire)
	w.mu.Unlock()
	return w
}

func (w *Watch) Context() context.Context { return w.ctx }

func (w *Watch) expire() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.paused > 0 {
		return
	}
	// A callback already scheduled by the old deadline can race a reset.
	if left := time.Until(w.deadline); left > 0 {
		w.timer.Reset(left)
		return
	}
	w.cancel(w.timeout())
}

func (w *Watch) arm() {
	w.deadline = time.Now().Add(w.remaining)
	w.timer.Reset(w.remaining)
}

func (w *Watch) Activity() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.remaining = w.interval
	if !w.closed && w.paused == 0 {
		w.arm()
	}
}

// Pause excludes local work. Pauses may nest and must be paired.
func (w *Watch) Pause() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	if w.paused == 0 {
		w.remaining = max(time.Nanosecond, time.Until(w.deadline))
		w.timer.Stop()
	}
	w.paused++
}

// Resume continues the remaining interval after local processing.
func (w *Watch) Resume() { w.resume(false) }

// Restart resumes with a full interval after a fresh read or user response.
func (w *Watch) Restart() { w.resume(true) }

func (w *Watch) resume(fresh bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.paused == 0 {
		return
	}
	w.paused--
	if fresh {
		w.remaining = w.interval
	}
	if w.paused == 0 {
		w.arm()
	}
}

func (w *Watch) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	w.timer.Stop()
	w.cancel(nil)
}
