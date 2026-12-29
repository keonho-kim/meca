// Purpose: Break cycles between workspace holders and scarce execution capacity.
// Pattern: Live wait edges only. Participants retain no sessions or payloads.
// Usage: Register a wait under the resource lock and remove it on every wake.
// Related: internal/processmemory/codemode.go, internal/tools/workspacegate/gate.go.
package admission

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

type actorKey struct{}
type Actor struct {
	id, visited uint64
	edges       map[*Wait]struct{}
}
type Wait struct {
	from, to *Actor
	owner    *Contention
	yield    chan struct{}
}

var sequence atomic.Uint64
var graph sync.Mutex

// All traversals already hold graph. Stamp each visited actor in place instead
// of allocating a map for each new edge through a long queue.
var traversal uint64

func Participant(ctx context.Context) context.Context {
	return context.WithValue(ctx, actorKey{}, &Actor{id: sequence.Add(1)})
}
func Current(ctx context.Context) *Actor { a, _ := ctx.Value(actorKey{}).(*Actor); return a }

// A process owner may need a VM to release its claim. Prefer yielding an
// unstarted workspace operation to cancelling a running command or controller.
func WorkspaceWait(ctx context.Context, to *Actor, owner *Contention, yield chan struct{}) *Wait {
	w := blocked(ctx, to, "workspace", yield)
	if owner != nil {
		if w == nil {
			w = new(Wait)
		}
		owner.change(1)
		w.owner = owner
	}
	return w
}

// SurfaceWait can defer a not-yet-started display to let an owner run.
func SurfaceWait(ctx context.Context, to *Actor, yield chan struct{}) *Wait {
	return blocked(ctx, to, "capacity", yield)
}
func CapacityWait(ctx context.Context, to *Actor) *Wait { return blocked(ctx, to, "capacity", nil) }
func blocked(ctx context.Context, to *Actor, resource string, yield chan struct{}) *Wait {
	from := Current(ctx)
	if from == nil || to == nil || from == to {
		return nil
	}
	w := &Wait{from: from, to: to}
	w.yield = yield
	graph.Lock()
	if from.edges == nil {
		from.edges = make(map[*Wait]struct{})
	}
	from.edges[w] = struct{}{}
	traversal++
	victim, cycle := trace(to, from)
	if cycle {
		if victim == nil {
			victim = w
		}
		if victim.yield != nil {
			select {
			case victim.yield <- struct{}{}:
			default:
			}
		}
	}
	graph.Unlock()
	if cycle || diagnostics.Enabled(ctx, diag.RuntimePhase) {
		diagnostics.Log(ctx, diag.RuntimePhase, "phase", "resource_wait", "operation", resource, "lease_id", from.id, "owner_id", to.id, "cycle", cycle)
	}
	return w
}
func trace(node, goal *Actor) (*Wait, bool) {
	if node == goal {
		return nil, true
	}
	if node.visited == traversal {
		return nil, false
	}
	node.visited = traversal
	for w := range node.edges {
		if victim, ok := trace(w.to, goal); ok {
			if w.yield != nil {
				return w, true
			}
			return victim, true
		}
	}
	return nil, false
}
func (w *Wait) Close() {
	if w == nil {
		return
	}
	if w.owner != nil {
		w.owner.change(-1)
	}
	if w.from != nil {
		graph.Lock()
		delete(w.from.edges, w)
		graph.Unlock()
	}
}
