// Purpose: Limit concurrent agent generations across all sessions in this process.
// Pattern: Cancellable admission at the model boundary.
// Usage: New supplies an acquisition function for each runner, including Team peers.
// Related: internal/agent/run/usage.go, internal/provider/connection/connection.go.
package agentrequest

import (
	"context"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/keonho-kim/meca/internal/provider/connection"
)

// Acquire all relevant capacity in one step. Queued local work cannot hold
// a global permit, and interactive children leave a permit for the parent.
const allSlots, localSlots = 4, 2

type modelClass struct{ local, child, parent bool }
type modelWait struct {
	modelClass
	ready chan struct{}
}
type generationSlots struct {
	mu                                  sync.Mutex
	all, local, children, localChildren int
	queue                               []*modelWait
	servedParent                        bool
}

var modelSlots generationSlots

func (s *generationSlots) available(c modelClass) bool {
	return s.all < allSlots && (!c.local || s.local < localSlots) &&
		(!c.child || s.children < allSlots-1 && (!c.local || s.localChildren < localSlots-1))
}

func (s *generationSlots) adjust(c modelClass, delta int) {
	s.all += delta
	if c.local {
		s.local += delta
	}
	if c.child {
		s.children += delta
		if c.local {
			s.localChildren += delta
		}
	}
}

func (s *generationSlots) forRequest(c connection.Connection, o Options) func(context.Context) (func(), error) {
	class := modelClass{local: localEndpoint(c), child: o.InteractiveChild,
		parent: !o.Delegated && o.SteeringReady != nil && o.Board.Shared()}
	waiting := o.ModelWaiting
	return func(ctx context.Context) (func(), error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.mu.Lock()
		if s.available(class) {
			s.adjust(class, 1)
			s.mu.Unlock()
		} else {
			w := &modelWait{modelClass: class, ready: make(chan struct{})}
			s.queue = append(s.queue, w)
			s.mu.Unlock()
			if waiting != nil {
				waiting()
			}
			select {
			case <-w.ready:
			case <-ctx.Done():
				s.mu.Lock()
				if i := slices.Index(s.queue, w); i >= 0 {
					s.queue = slices.Delete(s.queue, i, i+1)
					s.mu.Unlock()
					return nil, ctx.Err()
				}
				s.mu.Unlock() // Cancellation raced a grant. Return the transferred permit.
			}
		}
		if err := ctx.Err(); err != nil {
			s.release(class)
			return nil, err
		}
		return func() { s.release(class) }, nil
	}
}

// Hand off directly to the oldest eligible caller. Give an interactive
// parent first turn under saturation, then return to FIFO to avoid starvation.
func (s *generationSlots) release(c modelClass) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.adjust(c, -1)
	for len(s.queue) > 0 && s.all < allSlots {
		at := -1
		for i, w := range s.queue {
			if !s.available(w.modelClass) {
				continue
			}
			if at < 0 {
				at = i
			}
			if s.servedParent || w.parent {
				at = i
				break
			}
		}
		if at < 0 {
			return
		}
		w := s.queue[at]
		s.queue = slices.Delete(s.queue, at, at+1)
		s.servedParent = w.parent && len(s.queue) > 0
		s.adjust(w.modelClass, 1)
		close(w.ready)
	}
}

func localEndpoint(c connection.Connection) bool {
	if c.Kind == connection.Ollama || c.Kind == connection.LMStudio || c.Kind == connection.UnslothStudio {
		return true
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return false
	}
	host := u.Hostname()
	ip, _ := netip.ParseAddr(host)
	return strings.EqualFold(host, "localhost") || ip.IsLoopback()
}
