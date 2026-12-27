// Purpose: Commit native effects independently of the enclosing model-facing code result.
// Pattern: Ordered durable result application.
// Usage: Single and batch execution update facts and record every actual inner outcome.
// Related: internal/agent/run/code_result.go, internal/agent/run/observations.go.
package run

import (
	"context"
	"errors"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (s *execution) acceptResult(ctx context.Context, v validatedCall, outcome toolapi.Result, toolErr error, operation *runrecord.Event) error {
	failed := outcome.Failed
	if errors.Is(toolErr, errRuntimeRecord) {
		if outcome.Started {
			return errors.Join(toolErr, s.observeResult(v, outcome))
		}
		return toolErr
	}
	if (failed || toolErr != nil) && !interrupted(toolErr, outcome) {
		s.result.HadToolFailure = true
	}
	if ctx.Err() != nil {
		return errors.Join(ctx.Err(), s.observeResult(v, outcome))
	}
	if toolErr != nil || failed {
		failure := outcome.Failure
		if failure == nil {
			failure = faults.FailureOf(toolErr)
		}
		if failure == nil {
			failure = &faults.Failure{Code: diagcatalog.ExecutionFailed, Detail: diagcatalog.Text(diagcatalog.RunToolReportedFailure), Next: diagcatalog.Text(diagcatalog.RunInspectItsOutputBeforeChoosingAnotherAction)}
		}
		failure.Detail = s.runner.Redact(failure.Detail)
		outcome.Failure = failure
	}

	if err := s.observeResult(v, outcome); err != nil {
		return err
	}
	s.checkpoint.Phase = "observation"
	s.checkpoint.Observation = s.runner.Redact(outcome.Summary)
	if outcome.Started {
		s.checkpoint.ChangeRevision++
	}
	if outcome.Failure != nil {
		s.checkpoint.Blocker = s.runner.Redact(outcome.Failure.Detail)
	} else {
		s.checkpoint.Blocker = ""
	}
	event, err := s.checkpointEvent()
	if err != nil {
		return err
	}
	events := []runrecord.Event{event}
	if operation != nil {
		events = []runrecord.Event{*operation, event}
	}
	var receipt *runrecord.EventReference
	if s.code != nil && outcome.Skill == nil && len(events) > 1 && events[0].Kind == "tool_succeeded" && len(events[0].Output) > 0 {
		if _, ok := s.runner.Journal.(toolapi.HistoryReader); ok && s.runner.NewChunkMask != nil {
			receipt = new(runrecord.EventReference)
		}
	}
	if err := s.commitEvents(ctx, events, receipt); err != nil {
		return err
	}
	// A script may combine several file effects in one provider call. Track
	// their byte counts separately without inventing a token charge per effect.
	if (v.call.Name == "read_file" || toolapi.FileMutation(v.call.Name)) && diagnostics.Enabled(ctx, diagcatalog.RuntimePhase) {
		diagnostics.Log(ctx, diagcatalog.RuntimePhase, "phase", "file_io", "call_id", v.call.ParentExecutionID, "operation", v.call.Name, "argument_bytes", len(v.call.Arguments), "result_bytes", len(outcome.Content))
	}
	if receipt != nil && receipt.Sequence > 0 {
		operation.Reference = receipt
	}
	// Public team history omits private host requests. Retain the safe outcome
	// on the enclosing script without copying the host arguments or response.
	if s.code != nil && s.code.delivery == nil && operation != nil && codemode.NativeAction(v.call.Name).Group == "team" {
		if effect := operation.DisplayEffect(); effect.Kind != "" {
			s.code.delivery = &effect
		}
	}
	return s.acceptCodeResult(v, outcome, toolErr, receipt)
}

func interrupted(err error, outcome toolapi.Result) bool {
	return outcome.Failure != nil && diagcatalog.IsCoordination(outcome.Failure.Code) || errors.Is(err, context.Canceled) || outcome.Process != nil && outcome.Process.Status == "interrupted"
}
