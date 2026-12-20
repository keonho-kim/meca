// Purpose: Plan bounded host-tool waves and classify failures that stop code execution.
// Pattern: Serial owner with bounded parallel execution.
// Usage: Code dispatch uses these plans; one owner mutates runtime and journal state.
// Related: internal/agent/run/batch_wave.go, internal/agent/run/call_validation.go.
package run

import (
	"context"
	"errors"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

const maxParallelTools = 16

// An executor opts in only when it can resolve aliases and actual accesses.
type parallelExecutor interface {
	ParallelBatch(context.Context, policy.Scope, []toolapi.Call, []toolapi.Call, int) (toolapi.BatchPlan, error)
}

func (s *execution) planWave(ctx context.Context, active, calls []validatedCall) (toolapi.BatchPlan, error) {
	idle := toolapi.BatchPlan{PreparationConcurrency: 1}
	if len(calls) == 0 || len(active) >= maxParallelTools {
		return idle, nil
	}
	// Mutations of the assignment set cannot race with workspace checks.
	if s.runner.Delegation != nil {
		for _, c := range active {
			if codemode.IsSwarmControl(c.call.Name) {
				return idle, nil
			}
		}
		for i, c := range calls {
			if !codemode.IsSwarmControl(c.call.Name) {
				continue
			}
			if i > 0 {
				calls = calls[:i]
				break
			}
			if len(active) > 0 {
				return idle, nil
			}
			return toolapi.BatchPlan{Count: 1, PreparationConcurrency: 1}, nil
		}
	}
	planner, ok := s.runner.Tools.(parallelExecutor)
	if !ok {
		if len(active) != 0 {
			return idle, nil
		}
		return toolapi.BatchPlan{Count: 1, PreparationConcurrency: 1}, nil
	}
	var batch, running [maxParallelTools]toolapi.Call
	count := min(len(calls), maxParallelTools-len(active))
	for i := range count {
		batch[i] = calls[i].call
	}
	for i := range active {
		running[i] = active[i].call
	}
	plan, err := planner.ParallelBatch(ctx, s.runner.Scope, running[:len(active)], batch[:count], maxParallelTools)
	if err != nil {
		return plan, err
	}
	minimum := 0
	if len(active) == 0 {
		minimum = 1
	}
	if plan.Count < minimum || plan.Count > count || plan.PreparationConcurrency < 1 || plan.PreparationConcurrency > max(1, min(4, plan.Count)) {
		return plan, faults.Errorf(diagcatalog.RunInvalidParallelBatchBoundary)
	}
	return plan, nil
}

func fatalBatchError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, errRuntimeRecord) || faults.IsPanic(err) {
		return err
	}
	return nil
}
