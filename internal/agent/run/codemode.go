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
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/runtime/admission"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

var errCodeBoundary = faults.New(diag.FailedPrecondition, diag.CodeModelBoundary)

type operationLabel struct {
	Tool   string `json:"tool"`
	Action string `json:"action,omitempty"`
}

type codeObservation struct {
	sequence int64
	Ref      string `json:"ref,omitempty"`
	operationLabel
	readPath   string
	readKey    [32]byte
	sourceSlot int
	Saved      string          `json:"saved_output,omitempty"`
	Value      json.RawMessage `json:"response"`
	Source     *source.Public  `json:"source,omitempty"`
}

type codeExecution struct {
	verbatim            originals
	delivery            *toolapi.Effect
	console             json.RawMessage
	stdoutSegments      []codemode.StdoutSegment
	written             []string
	completed           int
	problem             *codemode.Problem
	awaitIndex          int
	awaitName           string
	notExecuted         []operationLabel
	await               toolapi.Await
	toolRejected        bool
	observed            int
	signature           [32]byte
	repeated            int
	call                toolapi.Call
	messageID           string
	replies             map[string]codemode.Reply
	observations        []codeObservation
	images              []media.Image
	steered             bool
	delegated           bool
	terminal            error
	calls               int
	instructionRevision uint64
	paged               bool
	sources             []string
	invocationRefs      []int64
	observedBytes       int
	history             *toolapi.HistoryUsage
	recall              *[32]byte
	observedThrough     int
	lastFailure         *codeObservation
	coordination        bool
	returnStatus        string
	evidence            modelapi.Evidence
	fallback            codeFallback
	commandAlerts       []codeObservation
	completions         []commandReceipt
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
	input.Role = s.channelRole()
	if input.Role != codemode.Parent {
		input.History = s.history
	}
	input.Observe = func(name, action string, raw json.RawMessage) error {
		safe, err := redaction.RedactJSON(raw, s.runner.Redact)
		if err != nil {
			return err
		}
		return state.fallback.collect(codeObservation{operationLabel: operationLabel{name, action}, Value: safe})
	}
	if b := s.runner.Board; b != nil {
		input.AgentName = b.Name
		if b.Shared() {
			input.Channel = s.communicate
			if b.Task > 0 {
				if commands, ok := s.runner.Tools.(toolapi.CommandExecutor); !ok || !commands.HasCommands() {
					ctx = admission.OrdinaryChild(ctx)
				}
				ctx = toolapi.WithObservationWake(ctx, b.Notifications())
			}
		}
	}
	input.Redact = s.runner.Redact

	result, err := s.runProgram(ctx, input)
	if state.await != nil && errors.Is(err, errCodeBoundary) && state.terminal == nil {
		s.traceSwarm(ctx, "wait_start")
		resumed, settled, waitErr := state.await(ctx)
		s.traceSwarm(ctx, "wait_end")
		if waitErr != nil {
			err = waitErr
		} else {
			if settled != nil {
				state.delivery = settled
			}
			projected, projectErr := codemode.ModelOutput(state.awaitName, resumed)
			if projectErr != nil {
				return projectErr
			}
			safe, maskErr := redaction.RedactJSON(projected, s.runner.Redact)
			if maskErr != nil {
				return errors.Join(errRuntimeRecord, maskErr)
			}
			state.observations[state.awaitIndex].Value = safe
		}
	}
	if result.History.Lists+result.History.Reads > 0 {
		h := result.History
		state.history = &h
	}
	state.calls = result.Calls
	state.console = result.Console
	state.stdoutSegments = result.StdoutSegments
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
	if status == "completed" {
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
	s.joinBatch = state.delegated && err == nil && state.lastFailure == nil && !state.toolRejected && state.instructionRevision == s.instructionRevision
	return errors.Join(fatalBatchError(ctx, err), state.terminal, ctx.Err())
}

func (s *execution) runProgram(ctx context.Context, input codemode.Program) (codemode.Result, error) {
	if s.context.bindings != nil {
		return s.context.bindings.Run(ctx, input, s.dispatchCode)
	}
	return input.Run(ctx, s.context.definitions, s.dispatchCode)
}
