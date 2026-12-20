// Purpose: Start bounded tool groups without overlapping active conflicting operations.
// Pattern: Native planning and completion on the serial dispatcher owner.
// Usage: Code dispatch starts workers only after admission, execution and durable intent.
// Related: internal/agent/run/batch.go, internal/agent/run/batch_wave.go.
package run

import (
	"errors"

	"github.com/keonho-kim/meca/internal/agent/model"
)

func (d *codeDispatcher) start() (bool, error) {
	s := d.execution
	calls, active := planCalls(d.pending, d.active)
	plan, err := s.planWave(d.ctx, active, calls)
	if err != nil {
		return false, err
	}
	if plan.Count == 0 {
		return false, nil
	}
	if err := d.checkInstructions(); err != nil {
		return false, err
	}
	tasks := d.pending[:plan.Count:plan.Count]
	defer clear(tasks)
	d.pending = d.pending[plan.Count:]
	calls = calls[:plan.Count]
	if len(calls) > 1 {
		batchID := "batch_" + calls[0].call.ExecutionID
		for i := range calls {
			calls[i].call.BatchID = batchID
			tasks[i].call = calls[i]
		}
	}
	ready, err := s.prepareWave(d.ctx, active, calls, plan.PreparationConcurrency)
	if err != nil {
		return false, err
	}
	if len(ready) == 0 {
		d.feedback = append(d.feedback, tasks...)
		return true, d.skipPending(skipAfterFailure, "A tool group was rejected; these pending calls did not execute.")
	}
	started := false
	defer func() {
		if !started {
			releaseReady(ready)
		}
	}()
	// Preparation can overlap earlier workers. Commit their outcomes
	// before admitting additional effects, including any terminal failure.
	failed, err := d.drain()
	if err == nil {
		err = d.checkInstructions()
	}
	if failed || err != nil {
		reason := skipAfterFailure
		if s.result.Departed {
			reason = skipForClosure
		} else if s.code.steered {
			reason = skipForInstruction
		}
		err = errors.Join(err, s.skipCalls(d.ctx, calls, reason, "An earlier operation or new instruction stopped this prepared group before execution."))
		d.feedback = append(d.feedback, tasks...)
		return true, err
	}
	if err := s.startExecutions(d.ctx, ready, s.emit); err != nil {
		return false, errors.Join(err, errRuntimeRecord, s.skipCalls(d.ctx, calls, skipForContext, err.Error()))
	}
	s.statistics.CountTools(0, int64(len(ready)))
	started = true
	for i, task := range tasks {
		task.ready = ready[i]
		d.active = append(d.active, task)
		ctx := task.ctx
		if task.call.call.Name == "mcp" {
			if d.samples == nil {
				d.samples = make(chan model.Sample)
			}
			ctx = model.WithSamples(ctx, d.samples)
		}
		d.workers.Go(func() {
			outcome, err := executePrepared(ctx, task.ready)
			d.completed <- codeCompletion{task: task, outcome: outcome, err: err}
		})
	}
	return true, nil
}

// Keep active and pending views in a single bounded allocation.
// Durable event pointers can outlive this wave, so never reuse its storage.
func planCalls(pending, active []*codeTask) ([]validatedCall, []validatedCall) {
	n := min(len(pending), maxParallelTools-len(active))
	buf := make([]validatedCall, n+len(active))
	for i, t := range pending[:n] {
		buf[i] = t.call
	}
	for i, t := range active {
		buf[n+i] = t.call
	}
	return buf[:n:n], buf[n:]
}
