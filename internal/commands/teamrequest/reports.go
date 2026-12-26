// Purpose: Yield completed assignments to the parent and block without consuming inference slots.
// Pattern: Request-owned event loop.
// Usage: Wait, stop and parent progress consume reports retained by the scheduler.
// Related: internal/commands/teamrequest/schedule.go, internal/agent/run/delegate.go.
package teamrequest

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type control struct {
	owner  *coordinator
	name   string
	target int
}

func (c *coordinator) control(call tool.Call) (tool.Execution, error) {
	op := &control{owner: c, name: call.Name, target: -1}
	if call.Name == "stop" {
		var args struct{ Task int }
		if err := json.Unmarshal(call.Arguments, &args); err != nil {
			return nil, err
		}
		if c.jobs[args.Task] == nil {
			return nil, fault.New(diag.InvalidArgument, diag.SwarmPending)
		}
		// A child may finish while the parent is generating this stop call.
		if !c.jobs[args.Task].active() && !slices.ContainsFunc(c.completed, func(r report) bool { return r.Task == args.Task }) {
			return nil, fault.New(diag.InvalidArgument, diag.SwarmPending)
		}
		op.target = args.Task
	}
	return op, nil
}

func (op *control) Preparation() tool.Preparation {
	return tool.Preparation{Name: op.name, Target: "Swarm"}
}
func (op *control) Execute(ctx context.Context) (tool.Result, error) {
	// Release the VM and its reservation before waiting for a report.
	return tool.Result{Started: true, Summary: "Swarm control", Await: func(waitCtx context.Context) (json.RawMessage, error) {
		r, err := op.owner.collect(waitCtx, op.target, true)
		return r.Content, err
	}}, nil
}
func (c *coordinator) Await(ctx context.Context) (string, error) {
	r, err := c.collect(ctx, -1, false)
	return string(r.Content), err
}

// Automatic collection joins the batch. Only an explicit wait asks for
// the next settlement. A decision request or user update wakes both.
func (c *coordinator) collect(ctx context.Context, stop int, next bool) (tool.Result, error) {
	steering := c.base.SteeringReady
	var notes <-chan struct{}
	if stop < 0 {
		notes = c.base.Board.Notifications()
	}
	for {
		if err := ctx.Err(); err != nil {
			return tool.Result{Started: true}, err
		}
		c.mu.Lock()
		if err := c.settlement; err != nil {
			c.mu.Unlock()
			return tool.Result{Started: true}, err
		}
		if stop >= 0 {
			j := c.jobs[stop]
			if j.active() && !j.stopping {
				discard := true
				if c.reader != nil {
					var err error
					discard, err = c.reader.CancelTask(ctx, stop)
					if err != nil {
						c.mu.Unlock()
						return tool.Result{}, err
					}
				}
				j.stopping = discard
			}
			if j.stopping && j.status == "queued" {
				c.completed = append(c.completed, c.finish(stop, report{Task: stop, Mode: j.mode, Status: "cancelled"}))
				c.schedule(ctx)
			} else if j.stopping && j.cancel != nil {
				j.cancel(discarded)
			}
			if !j.active() {
				stop = -1
			}
		}
		if len(c.activeIDs) == 0 || next && stop < 0 && len(c.completed) != 0 {
			reports := c.takeReports(next)
			c.mu.Unlock()
			return encodeReports(reports)
		}
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return tool.Result{Started: true}, ctx.Err()
		case <-c.changed:
			continue
		case _, open := <-steering:
			steering = nil
			if !open || stop >= 0 {
				continue
			}
		case <-notes:
		}
		c.mu.Lock()
		if err := c.settlement; err != nil {
			c.mu.Unlock()
			return tool.Result{Started: true}, err
		}
		reports := c.takeReports(next)
		c.mu.Unlock()
		if !next && len(reports) == 0 {
			return tool.Result{Started: true}, nil
		}
		return encodeReports(reports)
	}
}

// Caller holds mu. Transfer ownership before encoding outside the lock.
func (c *coordinator) takeReports(explicit bool) []report {
	results := c.completed
	c.completed = nil
	// An automatic wake already projects the live board. Never freeze its
	// running rows into history. Explicit controls still return the roster.
	if len(c.activeIDs) == 0 || !explicit && c.base.Board.Shared() {
		return results
	}
	for _, i := range c.activeIDs {
		j := c.jobs[i]
		if j.active() {
			results = append(results, report{Task: i, Mode: j.mode, Status: j.status})
		}
	}
	return results
}

func encodeReports(results []report) (tool.Result, error) {
	if results == nil {
		results = []report{}
	}
	data, err := json.Marshal(results)
	return tool.Result{Started: true, Content: data, Summary: "Swarm reports"}, err
}
