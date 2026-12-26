// Purpose: Let command owners regain control while a peer needs their workspace.
// Pattern: Level-triggered signal with the same lifetime as the blocking edges.
// Usage: Waiting observes the current state; releasing the final edge rearms it.
// Related: internal/runtime/admission/graph.go, internal/tools/local/process/command_control.go.
package admission

import (
	"context"
	"sync"
)

type contentionKey struct{}

type Contention struct {
	mu    sync.Mutex
	peers int
	ready chan struct{}
}

func Watch(ctx context.Context) (context.Context, *Contention) {
	c := new(Contention)
	return context.WithValue(ctx, contentionKey{}, c), c
}

func Owner(ctx context.Context) *Contention {
	c, _ := ctx.Value(contentionKey{}).(*Contention)
	return c
}

// Blocked stays readable across repeated explicit waits for the same command.
// Cancellation of the last conflicting waiter resets subsequent observations.
func (c *Contention) Blocked() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ready == nil {
		c.ready = make(chan struct{})
		if c.peers > 0 {
			close(c.ready)
		}
	}
	return c.ready
}

func (c *Contention) change(delta int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.peers += delta
	if c.peers == 0 {
		c.ready = nil
	} else if delta > 0 && c.peers == 1 && c.ready != nil {
		close(c.ready)
	}
}
