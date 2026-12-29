// Purpose: Record rejected calls and explain skipped siblings without replaying completed effects.
// Pattern: Ordered non-execution feedback.
// Usage: Single calls and batch dispatch use the same preparation failure path.
// Related: internal/agent/run/execute.go, internal/agent/run/batch_wave.go.
package run

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (s *execution) recordRejected(ctx context.Context, v validatedCall, outcome toolapi.Result, cause error, emit func(runrecord.Event) error) error {
	call := v.call
	failure := outcome.Failure
	if failure == nil {
		failure = faults.FailureOf(cause)
	}
	if failure == nil {
		return faults.Errorf(diagcatalog.RunRejectedCallRequiresItsCause)
	}
	copy := *failure
	copy.Detail = s.runner.Redact(copy.Detail)
	copy.Next = s.runner.Redact(copy.Next)
	failure = &copy
	body, err := json.Marshal(struct {
		Executed bool            `json:"executed"`
		Failure  *faults.Failure `json:"failure"`
	}{false, failure})
	if err != nil {
		return err
	}
	e := runrecord.Event{Kind: "tool_failed", CallID: call.ID, Call: &call, Text: s.runner.Redact(failure.Error()), Output: body}
	outcome.Failed, outcome.Failure = true, failure
	if interrupted(cause, outcome) {
		e.Kind = "tool_interrupted"
	}
	e.ErrorCode, e.OccurredAt = string(failure.Code), time.Now().UTC().Format(time.RFC3339Nano)
	if len(outcome.Content) == 0 {
		outcome.Content = body
	}
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.acceptResult(recordCtx, v, outcome, cause, &e); err != nil {
		return errors.Join(errRuntimeRecord, err)
	}
	return emit(e)
}

func (s *execution) rejectWave(ctx context.Context, calls []validatedCall, index int, outcome toolapi.Result, cause error) error {
	v := calls[index]
	outcome.Failed = true
	// A rejected preparation has no effects to inspect.
	if faults.Code(cause) == diagcatalog.InvalidArgument {
		outcome.Failure = invalidArguments(cause)
	} else if outcome.Failure == nil {
		outcome.Failure = faults.FailureOf(cause)
	}
	var result error
	reason := skipAfterFailure
	if outcome.Failure.Code == diagcatalog.InstructionChanged {
		reason = skipForInstruction
	} else if ctx.Err() != nil {
		reason = skipForInterruption
	}
	for i, call := range calls {
		if i == index {
			result = errors.Join(result, s.recordRejected(ctx, v, outcome, cause, s.emit))
		} else {
			result = errors.Join(result, s.skipCalls(ctx, []validatedCall{call}, reason, "Blocked by "+v.call.ID+" ("+v.call.Name+"); this call did not execute."))
		}
	}
	return result
}

type skipReason uint8

const (
	skipAfterFailure skipReason = iota
	skipForInstruction
	skipForObservation
	skipForContext
	skipForInterruption
)

func skippedFailure(reason skipReason, detail string) *faults.Failure {
	if reason == skipForInstruction {
		failure := faults.NewInstructionChanged()
		failure.Detail = detail
		return failure
	}
	failure := &faults.Failure{Code: diagcatalog.BatchNotExecuted, Detail: detail,
		Next: diagcatalog.Text(diagcatalog.RunPreserveCompletedSiblingResultsInspectTheBlocking)}
	switch reason {
	case skipForContext:
		failure.Next = diagcatalog.Text(diagcatalog.ContextFailureRecovery)
	case skipForInterruption:
		failure.Next = diagcatalog.Text(diagcatalog.InterruptedBatchRecovery)
	}
	return failure
}

func (s *execution) skipCalls(ctx context.Context, calls []validatedCall, reason skipReason, detail string) error {
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var result error
	detail = s.runner.Redact(detail)
	if reason == skipForObservation {
		detail = diagcatalog.Text(diagcatalog.CodeModelBoundary)
	}
	for _, v := range calls {
		failure := skippedFailure(reason, detail)
		body, err := json.Marshal(map[string]any{"executed": false, "call_id": v.call.ID, "tool": v.call.Name, "status": "skipped", "cause": detail})
		if err != nil {
			return err
		}
		outcome := toolapi.Result{Failed: true, Failure: failure, Content: body}
		event := runrecord.Event{Kind: "tool_skipped", ErrorCode: failure.Code, CallID: v.call.ID, Call: &v.call, Text: failure.Error(), Output: outcome.Content}
		if reason == skipForObservation {
			event.Text, event.ErrorCode = detail, ""
		}
		if err := s.recordSkip(recordCtx, v, outcome, event, reason); err != nil {
			return errors.Join(result, errRuntimeRecord, err)
		}
		if err := s.emit(event); err != nil {
			result = errors.Join(result, err)
		}
	}
	return result
}

// New user instructions supersede the original failure that stopped the batch.
func (s *execution) recordSkip(ctx context.Context, v validatedCall, outcome toolapi.Result, event runrecord.Event, reason skipReason) error {
	if err := s.recordEvents(ctx, []runrecord.Event{event}); err != nil {
		return err
	}
	if reason == skipForObservation {
		s.code.notExecuted = append(s.code.notExecuted, v.operation())
	}
	if reason == skipForInstruction {
		return s.acceptCodeResult(v, outcome, outcome.Failure, nil)
	}
	s.code.replies[v.call.ExecutionKey()] = codemode.Reply{Value: outcome.Content, Error: event.Text}
	return nil
}
