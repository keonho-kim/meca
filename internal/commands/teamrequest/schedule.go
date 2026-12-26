// Purpose: Own Swarm job transitions and release leases before handing off results.
// Pattern: One request owner with a bounded child completion channel.
// Usage: Batch admission and the scheduler advance jobs. Close joins unfinished children.
// Related: internal/commands/teamrequest/assignments.go, internal/commands/teamrequest/reports.go.
package teamrequest

import (
	"context"
	"fmt"
	"slices"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
)

// Only an explicit stop discards work. A parent failure can tear down the
// scheduler while the original request context is still valid.
var discarded = fault.New(diag.Canceled, diag.SwarmStopped)

func interruptedState(ctx context.Context) string {
	return work.InterruptedState(context.Cause(ctx) == discarded)
}

type completion struct {
	index  int
	result report
}

func (j *job) active() bool { return j.status == "running" || j.status == "queued" }

func (c *coordinator) launch(ctx context.Context, i int, t assignment, inputs []handoff) {
	ctx, cancel := context.WithCancelCause(ctx)
	c.jobs[i].cancel = cancel
	c.jobs[i].status = "running"
	c.jobs[i].queued = nil
	row := c.jobs[i].row
	c.phase(row, "running", "", "")
	if diagnostics.Enabled(ctx, diag.SwarmPhase) {
		diagnostics.Log(ctx, diag.SwarmPhase, "assignment", i, "phase", "launched", "operation", t.Mode, "resumed", t.Session != "")
	}
	options := c.base
	c.children.Go(func() {
		result := report{Task: i, Mode: t.Mode, Status: "failed", Session: t.Session}
		err := fault.Guard(func() error {
			return c.executeChild(ctx, options, row, t, inputs, &result)
		})
		if ctx.Err() != nil {
			if result.Status != "suspended" && result.Status != "completed" && result.settlement == nil {
				result.Status = interruptedState(ctx)
			}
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
			result.Report = c.service.assignments[row].Progress
			c.service.mu.Unlock()
		}
		result.seenPaths = nil
		c.done <- completion{i, result}
	})
}

func (c *coordinator) finish(i int, r report) report {
	j := c.jobs[i]
	if j.cancel != nil {
		j.cancel(nil)
		j.cancel = nil
	}
	at := slices.Index(c.activeIDs, i)
	c.activeIDs = slices.Delete(c.activeIDs, at, at+1)
	if c.base.Board.Shared() {
		r.Received = c.base.Board.Group.Finish(i)
	}
	if r.settlement != nil {
		c.settlement = r.settlement
	} else if (r.Status == "failed" || r.Status == "blocked") && c.reader != nil {
		r.Resumable = true
		j.resumable = true
		c.retries++
	}
	j.status = r.Status
	j.queued = nil
	if r.Session != "" {
		j.started = true
	}
	if r.Status == "blocked" {
		r.Report = fmt.Sprintf("↳ #%d", j.predecessor)
	}
	j.paths, j.ref, j.size = r.Paths, r.ref, len(r.Report)
	if c.reader != nil && r.ref.BoardPost > 0 && len(r.Report) > 32<<10 {
		// Large committed evidence has one source for the parent and dependants.
		// A grant is installed only when a dependent session actually starts.
		ref := fmt.Sprintf("%s%d", board.RefPrefix, r.ref.BoardPost)
		j.sharedRef = ref
		j.ref.Sequence = 0
		r.Report = board.Title(r.Report) + fmt.Sprintf("\nFull report: const {status, value} = await tools.history({action:'read',ref:'%s'})", ref)
		j.size = len(r.Report)
	}
	if j.ref.Sequence == 0 || c.service.StreamReport == nil {
		j.text = r.Report
	}

	if diagnostics.Enabled(c.requestCtx, diag.SwarmPhase) {
		diagnostics.Log(c.requestCtx, diag.SwarmPhase, "assignment", i, "phase", "finished", "session_id", r.Session, "status", r.Status, "count", len(r.Received))
	}
	c.publishResult(j.row, r)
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
	c.publishing.Lock()
	defer c.publishing.Unlock()
	c.publishPhase(i, r.Status, "", detail, "", "", &r)
}

// A committed report can satisfy only its declared recipient dependency.
// Normal directory and memory admission still apply. If the sender never
// reports, the dependency behaves like after.
func (c *coordinator) delivered(source, target int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	j := c.jobs[target]
	if j != nil && j.status == "queued" && j.queued.AfterReport > 0 && j.predecessor == source {
		j.predecessor = 0
		c.schedule(c.requestCtx)
		signal(c.admitted)
	}
}

// Queued assignments already own a slot. A blocked prerequisite resolves
// before its dependents, even when a retry reuses an earlier position.
func (c *coordinator) admit(ctx context.Context, reports []report) ([]report, bool) {
	before := len(c.activeIDs)
	running := 0
	// Finishing a blocked task removes its slot while we iterate.
	var current [config.MaxSwarmConcurrency]int
	active := append(current[:0], c.activeIDs...)
	for _, i := range active {
		if c.jobs[i].status == "running" {
			running++
		}
	}
	checked, high := false, false
	for _, i := range active {
		j := c.jobs[i]
		if j.status != "queued" {
			continue
		}
		t := *j.queued
		if j.predecessor > 0 {
			parent := c.jobs[j.predecessor]
			if parent.active() {
				continue
			}
			if parent.status == "cancelled" {
				reports = append(reports, c.finish(i, report{Task: i, Mode: t.Mode, Status: "cancelled"}))
				continue
			}
			if parent.status != "completed" {
				reports = append(reports, c.finish(i, report{Task: i, Mode: t.Mode, Status: "blocked"}))
				continue
			}
		}
		if limit := c.base.Config.SwarmConcurrency; limit > 0 && running >= limit {
			continue
		}
		if running > 0 && c.directoryBusy(t.Directory) {
			c.phase(j.row, "dependency", "", "")
			continue
		}
		if running > 0 && !checked {
			pressure := c.pressure
			if pressure == nil {
				pressure = processmemory.Pressure
			}
			value, err := pressure()
			checked, high = true, (err == nil && value) || processmemory.CodePressure()
		}
		if high {
			c.phase(j.row, "memory", "", "")
			continue
		}
		var inputs []handoff
		if j.predecessor > 0 {
			inputs = append(inputs, c.jobs[j.predecessor].handoff)
		}
		if t.input != nil && t.input.task != j.predecessor {
			inputs = append(inputs, *t.input)
		}
		for _, prior := range inputs {
			if prior.sharedRef != "" && !slices.Contains(t.Share, prior.sharedRef) {
				t.Share = append(t.Share, prior.sharedRef)
			}
		}
		c.launch(ctx, i, t, inputs)
		running++
	}
	// Retries can precede their prerequisite in admission order.
	if running == 0 && len(c.activeIDs) > 0 && len(c.activeIDs) < before {
		return c.admit(ctx, reports)
	}
	return reports, high
}

func (c *coordinator) Close() {
	if c.shutdown != nil {
		c.shutdown()
		<-c.stopped
	}

	for _, i := range slices.Clone(c.activeIDs) {
		j := c.jobs[i]
		if j.cancel != nil {
			j.cancel(nil)
		} else if j.status == "queued" {
			c.finish(i, report{Task: i, Mode: j.mode, Status: work.InterruptedState(j.stopping)})
		}
	}
	// Each outstanding child owns a unique channel slot even on early return.
	c.children.Wait()
	for len(c.activeIDs) > 0 {
		done := <-c.done
		c.finish(done.index, done.result)
	}
}
