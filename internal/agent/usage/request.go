// Purpose: Account for a request and its nested sessions without replaying child journals.
// Pattern: Request-scoped counters with one lock shared by related scopes.
// Usage: Model attempts update their own scope and its ancestors exactly once.
// Related: internal/agent/run/usage.go, internal/commands/teamrequest/request.go, internal/agent/usage/snapshot.go.
package usage

import (
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
)

// Request owns the lifetime of its active calls. No journal, prompt or stream is retained.
type Request struct {
	lastContext                        *model.ContextMeasurement
	peer                               bool
	mu                                 *sync.Mutex
	parent                             *Request
	started, busySince, first          time.Time
	active                             map[*Attempt]struct{}
	busy, measured, queue, preparation time.Duration
	done                               totals
	code, tools                        int64
	concurrent                         bool
}

// Each request owns a mutable accumulator. Snapshots detach it before
// adding provisional observations, so neither updates nor retries mutate a published total.
type totals struct {
	tokens            model.TokenUsage
	missing, received bool
}

func (t *totals) add(u *model.TokenUsage) {
	if u == nil {
		t.missing = true
		return
	}
	t.received = true
	t.missing = t.missing || u.Cost == nil
	t.tokens.Accumulate(*u)
}

func New(started time.Time) *Request {
	return &Request{mu: &sync.Mutex{}, started: started}
}

func (r *Request) Child() *Request {
	return &Request{parent: r, mu: r.mu, started: time.Now()}
}

// Peer contributes the latest individual context to the Team display.
// Swarm children have independent windows, even when the child is a Team.
func (r *Request) Peer() *Request {
	peer := r.Child()
	peer.peer = true
	return peer
}

// ObserveContext publishes an immutable measurement separate from billing.
// The parent never adds windows together or inherits a delegated context.
func (r *Request) ObserveContext(m model.ContextMeasurement) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastContext = &m
	if r.peer {
		r.parent.lastContext = &m
	}
}

// AddTiming sums per-call intervals including overlapping child calls.
// Neither interval contributes to the generation time used for throughput.
func (r *Request) AddTiming(queue, preparation time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for p := r; p != nil; p = p.parent {
		p.queue += queue
		p.preparation += preparation
	}
}

func (r *Request) CountTools(code, tools int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for p := r; p != nil; p = p.parent {
		p.code += code
		p.tools += tools
	}
}

// Each retry gets a distinct handle. A late update cannot reopen a closed attempt.
type Attempt struct {
	started          time.Time
	produced         bool
	received         int64
	owner            *Request
	current          model.TokenUsage
	cost             float64
	reported, closed bool
	speed            record.OutputSpeed
	sample           time.Time
}

func (r *Request) Begin() *Attempt {
	a := &Attempt{owner: r}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	a.started = now
	for p := r; p != nil; p = p.parent {
		if p.active == nil {
			p.active = make(map[*Attempt]struct{})
		}
		if len(p.active) == 0 {
			p.busySince = now
		} else {
			p.concurrent = true
		}
		p.active[a] = struct{}{}
	}
	return a
}

func (a *Attempt) Observe(u *model.TokenUsage, activity record.ModelActivity) {
	r := a.owner
	r.mu.Lock()
	defer r.mu.Unlock()
	if a.closed {
		return
	}
	if u != nil {
		if !a.reported || a.current.Output != u.Output {
			a.sample = time.Now()
			a.speed = activity.Speed
		}
		a.current = *u
		if u.Cost != nil {
			a.cost = *u.Cost
			a.current.Cost = &a.cost
		}
		a.reported = true
	}
	a.received = activity.ReceivedBytes
	if !activity.FirstOutput.IsZero() {
		a.produced = true
		for p := r; p != nil; p = p.parent {
			if p.first.IsZero() || activity.FirstOutput.Before(p.first) {
				p.first = activity.FirstOutput
			}
		}
	}
}

// Finish closes the wall-clock interval only when the last overlapping call returns.
func (a *Attempt) Finish(measured time.Duration) {
	r := a.owner
	r.mu.Lock()
	defer r.mu.Unlock()
	if a.closed {
		return
	}
	a.closed = true
	now := time.Now()
	var u *model.TokenUsage
	if a.reported {
		u = &a.current
	}
	for p := r; p != nil; p = p.parent {
		delete(p.active, a)
		if len(p.active) == 0 {
			p.busy += now.Sub(p.busySince)
		}
		p.done.add(u)
		p.measured += measured
	}
}
