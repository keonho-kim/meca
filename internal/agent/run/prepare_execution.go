// Purpose: Freeze one operation and its target metadata before durable execution intent.
// Pattern: Serial preparation boundary.
// Usage: Tool waves prepare owned operations before launching their bounded workers.
// Related: internal/agent/run/batch_prepare.go, internal/agent/run/execute.go, internal/commands/teamrequest/directories.go.
package run

import (
	"context"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

type readyExecution struct {
	call      toolapi.Call
	operation toolapi.Execution
	proposal  toolapi.Preparation
}

func (s *execution) freezeExecution(ctx context.Context, call toolapi.Call) (*readyExecution, toolapi.Result, error) {
	var outcome toolapi.Result
	if err := ctx.Err(); err != nil {
		return nil, outcome, err
	}
	if call.Name == "view_image" && !s.runner.ImageInput {
		return nil, outcome, &modelapi.ImageInputError{}
	}
	var op toolapi.Execution
	err := faults.Guard(func() error {
		var err error
		if d := s.runner.Delegation; d != nil && codemode.IsSwarmControl(call.Name) {
			op, err = d.Prepare(ctx, s.runner.Scope, call)
		} else {
			op, err = s.runner.Tools.Prepare(ctx, s.runner.Scope, call)
		}
		return err
	})
	if err != nil {
		outcome.Failure = faults.FailureOf(err)
		return nil, outcome, err
	}
	metadata := op.Preparation()
	if d := s.runner.Delegation; d != nil && d.Pending() {
		if err := d.CheckParent(call, metadata); err != nil {
			toolapi.Release(op)
			outcome.Failure = faults.FailureOf(err)
			return nil, outcome, err
		}
	}
	outcome.Target = metadata.Target
	return &readyExecution{call: call, operation: op, proposal: metadata}, outcome, nil
}
