// Purpose: Own Swarm job transitions and release leases before handing off results.
// Pattern: One request owner with a bounded child completion channel.
// Usage: Batch admission and the scheduler advance jobs. Close joins unfinished children.
// Related: internal/commands/teamrequest/assignments.go, internal/commands/teamrequest/reports.go.
package teamrequest

import (
	"context"
	"fmt"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
)

type completion struct {
	index  int
	result report
}

func (j *job) active() bool { return j.status == "running" || j.status == "queued" }

func (c *coordinator) launch(ctx context.Context, i int, t assignment, inputs []handoff) {
	ctx, cancel := context.WithCancel(ctx)
	c.jobs[i].cancel = cancel
	c.jobs[i].status = "running"
	c.phase(i, "running", "", "")
	options := c.base
	c.children.Go(func() {
		result := report{Task: i + 1, Mode: t.Mode, Status: "failed", Session: t.Session}
		err := fault.Guard(func() error {
			objective, err := c.service.withReports(ctx, t.Objective, inputs)
			if err != nil {
				return err
			}
			t.Objective = objective
			return c.executeChild(ctx, options, i, t, &result)
		})
		if ctx.Err() != nil {
			result.Status = "cancelled"
		} else if err != nil {
			result.Status = "failed"
			if result.Report == "" {
				result.Report = fault.PublicMessage(err, options.Vault.Redact)
			}
		}
		if result.Status == "failed" {
			f := result.evidence
			f.Code = fault.Code(err)
			if f.Code == "" {
				f.Code = diag.ExecutionFailed
			}
			f.Message = fault.PublicMessage(err, options.Vault.Redact)
			if f.Message == "" {
				f.Message = result.Report
			}
			result.Failure = &f
		}
		if result.Status == "cancelled" && result.Report == "" {
			c.service.mu.Lock()
			result.Report = c.service.assignments[i].Progress
			c.service.mu.Unlock()
		}
		result.seenPaths = nil
		c.done <- completion{i, result}
	})
}

func (c *coordinator) finish(i int, r report) report {
	j := &c.jobs[i]
	if j.cancel != nil {
		j.cancel()
		j.cancel = nil
	}
	c.pending--
	j.status = r.Status
	j.task = assignment{}
	if r.Session != "" {
		j.session = r.Session
	}
	if r.Status == "blocked" {
		r.Report = fmt.Sprintf("↳ #%d", j.predecessor+1)
	}
	j.report = handoff{paths: r.Paths, ref: r.ref, size: len(r.Report)}
	if j.report.ref.Sequence == 0 || c.service.StreamReport == nil {
		j.report.text = r.Report
	}
	j.report.task, j.report.status, j.report.objective = i+1, j.status, j.objective

	c.publishResult(i, r)
	return r
}

func (c *coordinator) publishResult(i int, r report) {
	detail := r.Warning
	if r.Failure != nil {
		detail = r.Failure.Code + " · " + r.Failure.Message
		if r.Failure.Tool != "" {
			detail = r.Failure.Tool + " · " + detail
		}
	}
	if r.Status == "blocked" {
		detail = r.Report
	}
	c.phase(i, r.Status, "", detail)
}

// Queued assignments already own a slot. A blocked prerequisite resolves
// before its dependents, even when a retry reuses an earlier position.
func (c *coordinator) admit(ctx context.Context, reports []report) ([]report, bool) {
	before := c.pending
	running := 0
	for _, j := range c.jobs {
		if j.status == "running" {
			running++
		}
	}
	checked, high := false, false
	for i := range c.jobs {
		j := &c.jobs[i]
		if j.status != "queued" {
			continue
		}
		t := j.task
		if j.predecessor >= 0 {
			parent := &c.jobs[j.predecessor]
			if parent.active() {
				continue
			}
			if parent.status != "completed" {
				reports = append(reports, c.finish(i, report{Task: i + 1, Mode: t.Mode, Status: "blocked"}))
				continue
			}
		}
		if running > 0 && c.directoryBusy(t.Directory) {
			c.phase(i, "dependency", "", "")
			continue
		}
		if running > 0 && !checked {
			pressure := c.pressure
			if pressure == nil {
				pressure = processmemory.Pressure
			}
			value, err := pressure()
			checked, high = true, err == nil && value
		}
		if high {
			c.phase(i, "memory", "", "")
			continue
		}
		var inputs []handoff
		for _, source := range []int{j.predecessor, t.From - 1} {
			if source >= 0 {
				inputs = append(inputs, c.jobs[source].report)
			}
		}
		c.launch(ctx, i, t, inputs)
		running++
	}
	// Reused slots can precede their prerequisite on the board.
	if running == 0 && c.pending > 0 && c.pending < before {
		return c.admit(ctx, reports)
	}
	return reports, high
}

func (c *coordinator) Close() {
	if c.shutdown != nil {
		c.shutdown()
		<-c.stopped
	}

	for i, j := range c.jobs {
		if j.cancel != nil {
			j.cancel()
		} else if j.status == "queued" {
			c.finish(i, report{Task: i + 1, Mode: j.mode, Status: "cancelled"})
		}
	}
	// Each outstanding child owns a unique channel slot even on early return.
	c.children.Wait()
	for c.pending > 0 {
		done := <-c.done
		c.finish(done.index, done.result)
	}
}
