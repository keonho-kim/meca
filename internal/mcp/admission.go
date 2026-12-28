// Purpose: Share one negotiated MCP session while isolating individual calls and their callbacks.
// Pattern: Cancellable initialization and fair shared or exclusive admission.
// Usage: Runtime.run leases a revision before entering execute.
// Related: internal/mcp/interaction.go, internal/mcp/runtime.go, internal/mcp/discovery.go.
package mcp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// MaxParallel bounds simultaneous response buffers on one connection.
const MaxParallel = 4

type clockKey struct{}

// Legacy reverse requests do not carry a parent ID. Only an exclusive owner
// may answer them. Modern input requests run on the initiating Go context.
// Caller holds Runtime.mu.
func (c *connection) caller(ctx context.Context) *inputClock {
	if c.retired {
		return nil
	}
	if clock, ok := ctx.Value(clockKey{}).(*inputClock); ok {
		if _, live := c.active[clock]; live {
			return clock
		}
		return nil
	}
	return c.exclusive
}

func (r *Runtime) begin(ctx context.Context, c *connection, exclusive, toolCall bool) (*inputClock, func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c.retired || r.closed {
		return nil, nil, stale()
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	ctx, stop := context.WithCancelCause(ctx)
	clock := r.startClock(ctx, stop, c, toolCall)
	if exclusive {
		c.exclusive = clock
	}
	return clock, func() {
		r.mu.Lock()
		delete(c.active, clock)
		if c.exclusive == clock {
			c.exclusive = nil
		}
		clock.timer.Stop()
		r.mu.Unlock()
		stop(context.Canceled)
	}, nil
}

func (r *Runtime) startClock(ctx context.Context, stop context.CancelCauseFunc, c *connection, toolCall bool) *inputClock {
	clock := &inputClock{ctx: ctx, stop: stop}
	if toolCall {
		clock.token = rand.Text()
	}
	c.active[clock] = struct{}{}
	clock.arm()
	clock.timer = time.AfterFunc(inputIdle, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if _, live := c.active[clock]; !live || clock.waiting != 0 {
			return
		}
		if left := time.Until(clock.until); left > 0 {
			clock.timer.Reset(left)
			return
		}
		stop(context.DeadlineExceeded)
	})
	return clock
}

// Start the transport only once. A cancelled opener leaves other callers
// free to establish their own connection without replaying an operation.
func (r *Runtime) ensure(ctx context.Context, c *connection, e entry) error {
	for {
		r.mu.Lock()
		if c.retired {
			r.mu.Unlock()
			return stale()
		}
		if c.ready {
			r.mu.Unlock()
			return nil
		}
		if wait := c.opening; wait != nil {
			r.mu.Unlock()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-wait:
				continue
			}
		}
		c.opening = make(chan struct{})
		r.mu.Unlock()
		clock, end, err := r.begin(ctx, c, true, false)
		if err == nil {
			if c.http != nil {
				c.http.CloseIdleConnections()
			}
			var full entry
			full, err = r.lookup(e.Server, true)
			if err == nil {
				c.session, err = r.connect(clock.ctx, full, c)
				if err != nil {
					err = failed(clock.ctx, "connection")
				}
			}
			end()
		}
		r.mu.Lock()
		c.ready = err == nil
		close(c.opening)
		c.opening = nil
		r.mu.Unlock()
		return err
	}
}

func (r *Runtime) execute(ctx context.Context, c *connection, e entry, q Request) (any, error) {
	if err := r.ensure(ctx, c, e); err != nil {
		return nil, err
	}
	weight := int64(MaxParallel)
	if c.parallel(q.Action, q.Params) && (accessFor(q.Action) == metadata || c.session.InitializeResult().ProtocolVersion >= "2026-07-28" || r.NonInteractive && !e.Sampling) {
		weight = 1
	}
	if err := c.gate.Acquire(ctx, weight); err != nil {
		return nil, err
	}
	// An exclusive mutation may have invalidated the hint while waiting.
	if weight == 1 && !c.parallel(q.Action, q.Params) {
		c.gate.Release(weight)
		weight = MaxParallel
		if err := c.gate.Acquire(ctx, weight); err != nil {
			return nil, err
		}
	}
	defer c.gate.Release(weight)
	if _, err := r.lookup(e.Server, false); err != nil {
		return nil, err
	}

	clock, end, err := r.begin(ctx, c, weight == MaxParallel, q.Action == "tools/call")
	if err != nil {
		return nil, err
	}
	defer end()
	scoped := context.WithValue(clock.ctx, clockKey{}, clock)
	value, err := r.invokeForPeer(scoped, c, e, q, clock)
	if err != nil {
		var known *fault.Error
		if errors.As(err, &known) {
			return nil, err
		}
		return nil, failed(scoped, "operation")
	}
	return value, nil
}

// Parallel reports scheduling eligibility only. It never authorizes a tool
// or relaxes protection against other workspace operations.
func (r *Runtime) Parallel(s Server, action string, params json.RawMessage) bool {
	if action != "tools/call" {
		return IsRead(action)
	}
	r.mu.Lock()
	c := r.live[s.Revision]
	r.mu.Unlock()
	return c != nil && c.parallel(action, params)
}

func (c *connection) parallel(action string, params json.RawMessage) bool {
	if action != "tools/call" {
		return IsRead(action)
	}
	var call struct{ Name string }
	return json.Unmarshal(params, &call) == nil && c.discovery.readOnly(call.Name)
}
