// Purpose: Return control to a waiting process owner when its effects block a peer.
// Pattern: A single coalesced notification, independent of process cancellation.
// Usage: Shared workspace leases signal only the commands that hold conflicting claims.
// Related: internal/tools/workspacegate/gate.go, internal/tools/team/workspace/waiters.go.
package admission

import (
	"context"
	"sync"
)

type contentionKey struct{}

type Contention struct {
	once  sync.Once
	ready chan struct{}
}

func Watch(ctx context.Context) (context.Context, <-chan struct{}) {
	c := &Contention{ready: make(chan struct{}, 1)}
	return context.WithValue(ctx, contentionKey{}, c), c.ready
}

func Owner(ctx context.Context) *Contention {
	c, _ := ctx.Value(contentionKey{}).(*Contention)
	return c
}

func (c *Contention) Signal() {
	if c != nil {
		c.once.Do(func() { c.ready <- struct{}{} })
	}
}
