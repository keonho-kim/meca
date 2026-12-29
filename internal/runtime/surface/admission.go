// Purpose: Coordinate finite GUI capacity with the existing wait graph.
// Pattern: FIFO admission with per-waiter wakeups and cycle-safe deferral.
// Usage: Sessions retain a slot until shutdown. Release never needs a worker.
// Related: internal/runtime/admission/graph.go, internal/tools/browser/admission.go.
package surface

import (
	"container/list"
	"context"
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/admission"
)

// Busy is returned before any action when waiting would close a dependency cycle.
var Busy = fault.New(diag.ResourceExhausted, diag.SurfaceBusy)

type Pool struct {
	name    string
	limit   int
	mu      sync.Mutex
	queue   list.List
	holders map[*holder]struct{}
}
type holder struct{ actor *admission.Actor }
type waiter struct {
	actor *admission.Actor
	wake  chan struct{}
}

func NewPool(name string, limit int) *Pool {
	return &Pool{name: name, limit: limit, holders: make(map[*holder]struct{})}
}

func (p *Pool) Limit() int { return p.limit }
func (p *Pool) InUse() int { p.mu.Lock(); defer p.mu.Unlock(); return len(p.holders) }

func (p *Pool) notify() {
	if first := p.queue.Front(); first != nil {
		select {
		case first.Value.(*waiter).wake <- struct{}{}:
		default:
		}
	}
}

func (p *Pool) take(actor *admission.Actor) func() {
	token := &holder{actor}
	p.holders[token] = struct{}{}
	return sync.OnceFunc(func() {
		p.mu.Lock()
		delete(p.holders, token)
		p.notify()
		p.mu.Unlock()
	})
}

func (p *Pool) Acquire(ctx context.Context, stop <-chan struct{}, wait bool) (func(), error) {
	actor := admission.Current(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	var entry *list.Element
	var pending *waiter
	defer func() {
		if entry == nil {
			return
		}
		// Rebind a successor's dependency even on cancellation.
		if next := entry.Next(); next != nil {
			select {
			case next.Value.(*waiter).wake <- struct{}{}:
			default:
			}
		}
		p.queue.Remove(entry)
	}()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-stop:
			return nil, context.Canceled
		default:
		}
		if p.queue.Front() == entry && len(p.holders) < p.limit {
			return p.take(actor), nil
		}
		if !wait {
			return nil, Busy
		}
		if entry == nil {
			pending = &waiter{actor, make(chan struct{}, 1)}
			entry = p.queue.PushBack(pending)
			p.mu.Unlock()
			admission.Waiting(ctx, "capacity")
			if diagnostics.Enabled(ctx, diag.RuntimePhase) {
				diagnostics.Log(ctx, diag.RuntimePhase, "phase", "resource_wait", "operation", p.name, "active", p.InUse(), "capacity", p.Limit())
			}
			p.mu.Lock()
			continue
		}
		yield := make(chan struct{}, 1)
		var edges []*admission.Wait
		if prev := entry.Prev(); prev != nil {
			edges = append(edges, admission.SurfaceWait(ctx, prev.Value.(*waiter).actor, yield))
		} else {
			for owned := range p.holders {
				if actor != nil && owned.actor == actor {
					for _, edge := range edges {
						edge.Close()
					}
					return nil, Busy
				}
				edges = append(edges, admission.SurfaceWait(ctx, owned.actor, yield))
			}
		}
		p.mu.Unlock()
		cycle := false
		select {
		case <-ctx.Done():
		case <-stop:
		case <-pending.wake:
		case <-yield:
			cycle = true
		}
		for _, edge := range edges {
			edge.Close()
		}
		p.mu.Lock()
		if cycle {
			return nil, Busy
		}
	}
}

// Shutdown joins an in-flight action or preview. Cancellation of the parent
// request leaves a separate, bounded opportunity for cleanup.
func Shutdown(ctx context.Context, gate chan struct{}, stop func(context.Context) error) error {
	if ctx.Err() != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		ctx = cleanup
	}
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
		return stop(ctx)
	case <-ctx.Done():
		return ctx.Err()
	}
}
