// Purpose: Release finished assignments and start ready work independently of parent inference.
// Pattern: One cancellable event loop per active Swarm request.
// Usage: The first batch starts the loop, and Close joins it before draining workers.
// Related: internal/commands/teamrequest/schedule.go, internal/commands/teamrequest/reports.go.
package teamrequest

import (
	"context"
	"github.com/keonho-kim/meca/internal/processmemory"
	"time"
)

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (c *coordinator) start(ctx context.Context) {
	ctx, c.shutdown = context.WithCancel(ctx)
	c.done = make(chan completion, c.base.Config.SwarmConcurrency)
	c.changed = make(chan struct{}, 1)
	c.admitted = make(chan struct{}, 1)
	c.stopped = make(chan struct{})
	go c.runScheduler(ctx)
}

// Only outstanding assignments consume concurrent slots. Only the
// parent consumes reports, and only at an assignment or decision boundary.
func (c *coordinator) schedule(ctx context.Context) {
	if c.settlement != nil {
		signal(c.changed)
		return
	}
	c.completed, c.pressureWait = c.admit(ctx, c.completed)
	if len(c.completed) > 0 {
		signal(c.changed)
	}
}

func (c *coordinator) runScheduler(ctx context.Context) {
	defer close(c.stopped)
	var watch, retry <-chan time.Time
	var capacity <-chan struct{}
	for {
		var item completion
		var finished bool
		select {
		case <-ctx.Done():
			return
		case item = <-c.done:
			finished = true
		case <-c.admitted:
		case now := <-watch:
			watch = nil
			c.checkSilence(now)
		case <-capacity:
			capacity = nil
			retry = nil
		case <-retry:
			retry = nil
		}
		c.mu.Lock()
		if finished {
			c.completed = append(c.completed, c.finish(item.index, item.result))
		}
		if ctx.Err() == nil && (finished || c.pressureWait && retry == nil) {
			c.schedule(ctx)
		}
		if len(c.activeSlots) > 0 && watch == nil {
			watch = time.After(5 * time.Second)
		}
		if !c.pressureWait {
			capacity, retry = nil, nil
		} else if retry == nil {
			capacity = processmemory.CodeCapacityChange()
			retry = time.After(time.Second)
		}
		c.mu.Unlock()
	}
}
