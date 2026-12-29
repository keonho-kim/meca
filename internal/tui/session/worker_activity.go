// Purpose: Own worker status, cancellation linkage and bounded activity clocks.
// Pattern: Event-loop-owned lifecycle state.
// Usage: Runtime and setup handlers set timing state; the event loop supplies status-clock updates.
// Related: internal/tui/session/event_loop.go, internal/tui/session/activity.go, internal/tui/session/worker_state.go.
package session

import (
	"context"
	"time"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

type workerActivity struct {
	state          workerState
	cancel         context.CancelFunc
	elapsedStarted time.Time
	elapsed        time.Duration
	indicatorTimer *time.Ticker
	indicatorTicks <-chan time.Time
	indicatorDots  int
	indicators     map[string]string
	executing      bool
}

func (a *app) startElapsed() {
	a.stopElapsed()
	a.work.elapsedStarted = time.Now()
	a.work.elapsed = 0
}

func (a *app) updateElapsed(now time.Time) bool {
	w := &a.work
	if w.elapsedStarted.IsZero() {
		return false
	}
	previous := w.elapsed
	w.elapsed = max(0, now.Sub(w.elapsedStarted))
	if previous/time.Second == w.elapsed/time.Second {
		return false
	}
	a.updateCommandActivity()
	return true
}

func (a *app) stopElapsed() {
	w := &a.work
	if w.elapsedStarted.IsZero() {
		return
	}
	w.elapsed = max(0, time.Since(w.elapsedStarted))
	w.elapsedStarted = time.Time{}
	a.updateCommandActivity()
}

func (w *workerActivity) advanceIndicator() {
	if w.indicatorTicks != nil {
		w.indicatorDots = w.indicatorDots%3 + 1
	}
}

func (w *workerActivity) observeIndicator(event *runrecord.Event) {
	if w.state.stopping() {
		return
	}
	old := w.indicators[event.Agent]
	next := event.NextIndicator(old)
	if next == old {
		return
	}
	if next == "" {
		delete(w.indicators, event.Agent)
	} else {
		if w.indicators == nil {
			w.indicators = make(map[string]string)
		}
		w.indicators[event.Agent] = next
	}
	w.refreshIndicator()
}

func (w *workerActivity) hasIndicator(kind string) bool {
	for _, v := range w.indicators {
		if v == kind {
			return true
		}
	}
	return false
}

func (w *workerActivity) refreshIndicator() {
	if len(w.indicators) > 0 || w.executing {
		if w.indicatorTimer == nil {
			w.indicatorDots = 1
			w.indicatorTimer = time.NewTicker(400 * time.Millisecond)
			w.indicatorTicks = w.indicatorTimer.C
		}
		return
	}
	if w.indicatorTimer != nil {
		w.indicatorTimer.Stop()
	}
	w.indicatorTimer, w.indicatorTicks, w.indicatorDots = nil, nil, 0
}
