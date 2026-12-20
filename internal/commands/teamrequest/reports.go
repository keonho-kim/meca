// Purpose: Yield completed assignments to the parent and block without consuming inference slots.
// Pattern: Request-owned event loop.
// Usage: Wait, stop and parent progress consume reports retained by the scheduler.
// Related: internal/commands/teamrequest/schedule.go, internal/agent/run/delegate.go.
package teamrequest

import (
	"context"
	"encoding/json"
	"slices"
	"time"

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
		if args.Task < 1 || args.Task > len(c.jobs) {
			return nil, fault.New(diag.InvalidArgument, diag.SwarmPending)
		}
		// A child may finish while the parent is generating this stop call.
		if !c.jobs[args.Task-1].active() && !slices.ContainsFunc(c.completed, func(r report) bool { return r.Task == args.Task }) {
			return nil, fault.New(diag.InvalidArgument, diag.SwarmPending)
		}
		op.target = args.Task - 1
	}
	return op, nil
}

func (op *control) Preparation() tool.Preparation {
	return tool.Preparation{Name: op.name, Target: "Swarm"}
}
func (op *control) Execute(ctx context.Context) (tool.Result, error) {
	return op.owner.collect(ctx, op.target)
}
func (c *coordinator) Await(ctx context.Context) (string, error) {
	r, err := c.collect(ctx, -1)
	return string(r.Content), err
}

func (c *coordinator) collect(ctx context.Context, stop int) (tool.Result, error) {
	var flush <-chan time.Time
	steering := c.base.SteeringReady
	var notes <-chan struct{}
	if b := c.base.Board; b != nil && b.Inbox != nil && stop < 0 {
		notes = b.Inbox.Ready
	}
	for {
		if err := ctx.Err(); err != nil {
			return tool.Result{Started: true}, err
		}
		c.mu.Lock()
		if stop >= 0 {
			j := &c.jobs[stop]
			if j.status == "queued" {
				c.completed = append(c.completed, c.finish(stop, report{Task: stop + 1, Mode: j.mode, Status: "cancelled"}))
				c.schedule(ctx)
			} else if j.cancel != nil {
				j.cancel()
			}
			if !j.active() {
				stop = -1
			}
		}
		if c.pending == 0 {
			reports := c.takeReports()
			c.mu.Unlock()
			return encodeReports(reports)
		}
		if len(c.completed) > 0 && flush == nil && stop < 0 {
			flush = time.After(120 * time.Millisecond)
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
		case <-flush:
			flush = nil
		}
		c.mu.Lock()
		reports := c.takeReports()
		c.mu.Unlock()
		return encodeReports(reports)
	}
}

// Caller holds mu. Transfer ownership before encoding outside the lock.
func (c *coordinator) takeReports() []report {
	results := c.completed
	c.completed = nil
	for i := range c.jobs {
		j := &c.jobs[i]
		if j.active() {
			results = append(results, report{Task: i + 1, Mode: j.mode, Status: j.status})
		}
	}
	return results
}

func encodeReports(results []report) (tool.Result, error) {
	data, err := json.Marshal(results)
	return tool.Result{Started: true, Content: data, Summary: "Swarm reports"}, err
}
