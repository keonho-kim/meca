// Purpose: Own pending call admission, response consumption and cancellation cleanup.
// Pattern: One-shot call state owned by Registry.
// Usage: Generator and Executor join calls before releasing their resources.
// Related: internal/host/registry.go, internal/host/contracts.go.
package host

import (
	"context"
	"crypto/rand"
	"slices"
	"sync"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Call struct {
	ID           string
	registry     *Registry
	connection   string
	hashes       [][32]byte
	responses    []Response
	done         bool
	disconnected bool
	err          error
	bytes        int
	once         sync.Once
}

func (r *Registry) Begin(ctx context.Context, id, kind string, payload []byte) (*Call, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(payload) > MaxPayloadBytes {
		return nil, fault.New(diag.ResourceExhausted, diag.HostCapacity)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || id == "" || r.connection.ID != id || r.everSubscribed && !r.subscribed {
		return nil, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	if len(r.pending) >= MaxCalls || r.bytes+len(payload) > MaxRetainedBytes {
		return nil, fault.New(diag.ResourceExhausted, diag.HostCapacity)
	}
	c := &Call{ID: "call_" + rand.Text(), registry: r, connection: id, bytes: len(payload)}
	r.pending[c.ID] = c
	r.bytes += len(payload)
	deadline, _ := ctx.Deadline()
	scope, _ := ctx.Value(scopeKey{}).(Scope)
	r.appendEvent(Envelope{Call: c.ID, Kind: kind, Scope: scope, Deadline: deadline, Payload: payload})
	return c, nil
}
func (c *Call) Next(ctx context.Context) (Response, error) {
	r := c.registry
	for {
		r.mu.Lock()
		if len(c.responses) > 0 {
			e := c.responses[0]
			c.responses = slices.Delete(c.responses, 0, 1)
			r.bytes -= len(e.Payload)
			r.mu.Unlock()
			return e, nil
		}
		err := c.err
		if err == nil && c.disconnected {
			c.disconnected = false
			err = fault.New(diag.Unavailable, diag.HostUnavailable)
		}
		if err == nil && c.done {
			err = fault.New(diag.Conflict, diag.HostConflict)
		}
		if err == nil && (r.closed || c.connection != r.connection.ID) {
			err = fault.New(diag.Unavailable, diag.HostUnavailable)
		}
		if err == nil && r.changed == nil {
			r.changed = make(chan struct{})
		}
		changed := r.changed
		r.mu.Unlock()
		if err != nil {
			return Response{}, err
		}
		select {
		case <-ctx.Done():
			return Response{}, ctx.Err()
		case <-changed:
		}
	}
}
func (c *Call) Release() {
	c.once.Do(func() {
		r := c.registry
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.pending[c.ID] != c {
			return
		}
		if !c.done {
			r.appendEvent(Envelope{Call: c.ID, Kind: "cancel"})
		}
		for _, e := range c.responses {
			r.bytes -= len(e.Payload)
		}
		c.responses = nil
		delete(r.pending, c.ID)
		if !c.done {
			c.err = context.Canceled
		}
		r.bytes -= c.bytes
		for i := range r.events {
			if r.events[i].Call == c.ID {
				r.events[i].Payload = nil
			}
		}
		if c.done {
			r.recent[c.ID] = c.hashes
			r.order = append(r.order, c.ID)
			if len(r.order) > 128 {
				delete(r.recent, r.order[0])
				r.order = slices.Delete(r.order, 0, 1)
			}
		}
		c.hashes = nil
		r.wake()
	})
}

func (r *Registry) Notify(id, kind, ref string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed && r.connection.ID == id {
		r.appendEvent(Envelope{Kind: kind, Call: ref})
	}
}
