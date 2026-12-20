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
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *execution) acceptResult(ctx context.Context, v validatedCall, outcome toolapi.Result, toolErr error, events ...runrecord.Event) error {
	failed := outcome.Failed
	if errors.Is(toolErr, errRuntimeRecord) {
		if outcome.Started {
			return errors.Join(toolErr, s.observeResult(v, outcome))
		}
		return toolErr
	}
	if outcome.Depart && toolErr == nil && !failed {
		s.result.Departed = true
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
	events = append(events, event)
	if s.code == nil && s.runner.Delegation != nil {
		return s.saveReport(ctx, v.call, outcome, events)
	}
	var receipt *runrecord.EventReference
	if s.code != nil && len(events) > 1 && events[0].Kind == "tool_succeeded" && len(events[0].Output) > 0 {
		if _, ok := s.runner.Journal.(toolapi.HistoryReader); ok && s.runner.NewChunkMask != nil {
			receipt = new(runrecord.EventReference)
		}
	}
	if err := s.commitEvents(ctx, events, receipt); err != nil {
		return err
	}
	return s.acceptCodeResult(v, outcome, toolErr, receipt)
}

func interrupted(err error, outcome toolapi.Result) bool {
	return errors.Is(err, context.Canceled) || outcome.Process != nil && outcome.Process.Status == "interrupted"
}
