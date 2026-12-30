// Purpose: Validate model calls against the tools exposed in this mode.
// Pattern: Single Code Mode input boundary.
// Usage: The decision loop validates the complete response before saving or running code.
// Related: internal/tools/codemode/catalog.go, internal/agent/run/codemode.go.
package run

import (
	"context"
	"errors"

	"github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

// Reconcile the original decision with any instructions received during generation.
// Only admitted code obtains a result allowance or reaches the executor.
func (s *execution) handleToolDecision(ctx context.Context, d *decisionRequest, reply model.Response) error {
	s.commandReview = ""
	_, err := s.admitContext(ctx, "")
	if err == nil {
		err = s.checkSteering(ctx, d.instructionRevision)
	}
	if err != nil {
		var failure *faults.Failure
		if errors.As(err, &failure) && failure.Code == diag.InstructionChanged {
			s.traceSwarm(ctx, "superseded")
			return s.returnToolFeedback(ctx, reply, "An instruction changed before execution. Nothing in this response executed. Reconsider the candidates using the latest instructions.", nil)
		}
		return err
	}
	call, problem := s.validateModelCall(reply.Calls, d.request.Tools)
	if problem != nil {
		return s.rejectInvalidCall(ctx, reply, problem)
	}
	if s.context.resultAllowance >= 0 {
		ctx = toolapi.WithDecision(ctx, s.context.resultAllowance, s.context.webFetchUserInput)
	}
	return s.executeModelCall(ctx, reply, call, d.supplied)
}

func (s *execution) validateModelCall(calls []toolapi.Call, offered []toolapi.Definition) (validatedCall, error) {
	if len(calls) != 1 {
		return validatedCall{}, faults.New(diag.InvalidArgument, diag.CodeSingleCall)
	}
	call := calls[0]
	call.ParentExecutionID = ""
	if err := call.CheckIdentity(); err != nil {
		return validatedCall{}, err
	}
	def := toolDefinition(offered, call.Name)
	if def == nil {
		if hint := codemode.CallHint(s.context.definitions, call.Name); hint != "" {
			return validatedCall{}, faults.New(diag.InvalidArgument, diag.CodeNestedTool, hint)
		}
		return validatedCall{}, faults.New(diag.InvalidArgument, diag.CodeOnlyTool)
	}
	if len(call.Arguments) > s.limits.MaxArgumentBytes {
		return validatedCall{}, faults.Errorf(diag.RunArgumentsExceedTheConfiguredByteLimitNarrow, s.limits.MaxArgumentBytes)
	}
	_, err := toolapi.ValidateArguments(*def, call.Arguments)
	if err != nil {
		return validatedCall{}, err
	}
	return validatedCall{call: s.identifyCall(call), definition: *def}, nil
}
