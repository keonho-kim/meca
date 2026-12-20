// Purpose: Own code execution, admission, dispatch and termination.
// Pattern: Request-owned orchestration with nested durable effects.
// Usage: The decision loop dispatches validated model calls here.
// Related: internal/agent/run/code_dispatch.go, internal/agent/run/code_finish.go.
package run

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"

	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

var errCodeBoundary = faults.New(diag.FailedPrecondition, diag.CodeModelBoundary)

type codeObservation struct {
	Tool   string          `json:"tool"`
	Saved  string          `json:"saved_output,omitempty"`
	Value  json.RawMessage `json:"value"`
	Source *source.Public  `json:"source,omitempty"`
}

type codeExecution struct {
	console             json.RawMessage
	written             []string
	completed           int
	problem             *codemode.Problem
	awaitIndex          int
	notExecuted         []string
	await               func(context.Context) (json.RawMessage, error)
	toolRejected        bool
	observed            int
	signature           [32]byte
	repeated            int
	call                toolapi.Call
	messageID           string
	replies             map[string]codemode.Reply
	observations        []codeObservation
	skillBytes          int
	images              []media.Image
	steered             bool
	terminal            error
	calls               int
	instructionRevision uint64
	paged               bool
	sources             []string
	bulk                bool
	history             *toolapi.HistoryUsage
	observedThrough     int
	lastFailure         *codeObservation
	returnStatus        string
	fallback            codeFallback
	commandAlerts       []codeObservation
}

func (s *execution) executeModelCall(ctx context.Context, reply modelapi.Response, call validatedCall, observedThrough int) error {
	reply.Calls = []toolapi.Call{call.call}
	if err := s.save(ctx, modelapi.Message{Role: "assistant", Content: reply.Text, Reasoning: reply.Reasoning, ReasoningState: reply.ReasoningState, Calls: reply.Calls, PreserveObservations: true}); err != nil {
		return err
	}
	if reply.Text != "" {
		if err := s.emit(runrecord.Event{Kind: "progress", Text: reply.Text}); err != nil {
			return err
		}
	}
	if s.runner.Delegation != nil && call.definition.Native {
		s.acknowledgeObservations(observedThrough)
		s.repetition = repetition{}
		return s.delegate(ctx, []validatedCall{call})
	}
	return s.executeCode(ctx, call.call, observedThrough)
}

func (s *execution) executeCode(ctx context.Context, call toolapi.Call, observedThrough int) error {
	state := &codeExecution{call: call, messageID: "code_" + rand.Text(), replies: make(map[string]codemode.Reply), instructionRevision: s.instructionRevision, observedThrough: observedThrough}
	s.code = state
	defer func() { s.code = nil }()
	s.checkpoint.Tool, s.checkpoint.Phase = codemode.Name, "execution"
	started := runrecord.Event{Kind: "tool_started", CallID: call.ID, Call: &call, Text: "Running code"}
	if err := s.persist(ctx, started); err != nil {
		return errors.Join(err, s.finishCode(ctx, state, nil, "not_executed", err))
	}
	if err := s.emit(started); err != nil {
		return errors.Join(err, s.finishCode(ctx, state, nil, "not_executed", err))
	}
	s.statistics.CountTools(1, 0)
	var input codemode.Program
	if err := json.Unmarshal(call.Arguments, &input); err != nil {
		return errors.Join(err, s.finishCode(ctx, state, nil, "not_executed", err))
	}
	input.Directory = s.runner.ProjectRoot
	input.History = s.history
	if b := s.runner.Board; b != nil {
		input.AgentName = b.Name
		if b.Shared() {
			input.Publish = s.publishNote
		}
	}
	input.Redact = s.runner.Redact

	defs := s.context.definitions
	if d := s.runner.Delegation; d != nil && !d.CanInvestigate() {
		defs = nil
	}
	result, err := input.Run(ctx, defs, func(ctx context.Context, calls []codemode.Call, deliver codemode.Deliver) error {
		return s.dispatchCode(ctx, calls, deliver)
	})
	if state.await != nil && errors.Is(err, errCodeBoundary) && state.terminal == nil {
		resumed, waitErr := state.await(ctx)
		if waitErr != nil {
			err = waitErr
		} else {
			state.observations[state.awaitIndex].Value = resumed
		}
	}
	if result.History.Lists+result.History.Reads > 0 {
		h := result.History
		state.history = &h
	}
	state.calls = result.Calls
	state.console = result.Console
	state.problem = result.Problem
	state.toolRejected = result.ToolRejected
	if state.observed == 0 && err != nil && !errors.Is(err, errCodeBoundary) && state.terminal == nil {
		state.signature = callSignature(call.Name, call.Arguments, []byte(err.Error()))
	} else if state.observed != 1 {
		state.signature = [32]byte{}
	}
	state.repeated = s.repeated(state.signature)
	status := "completed"
	if err != nil {
		status = "error"
	}
	if errors.Is(err, errCodeBoundary) {
		status, err = "needs_model", nil
	}
	if s.result.Departed && err == nil {
		status = "completed"
	}
	if status == "completed" && !s.result.Departed {
		state.returnStatus = "undefined"
		if result.Defined {
			state.returnStatus = "value"
		}
	}
	if saveErr := s.finishCode(ctx, state, result.Value, status, err); saveErr != nil {
		return errors.Join(err, saveErr, state.terminal)
	}
	if state.terminal != nil {
		return errors.Join(state.terminal, fatalBatchError(ctx, err), ctx.Err())
	}
	if state.repeated >= repeatLimit {
		if err != nil {
			return faults.New(diag.FailedPrecondition, diag.RunRepeatedInvalidCall, s.runner.Redact(err.Error()))
		}
		return faults.Errorf(diag.RunRepeatedTool)
	}
	if state.steered || state.await != nil {
		return err
	}
	return errors.Join(fatalBatchError(ctx, err), state.terminal, ctx.Err())
}
