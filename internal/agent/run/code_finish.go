// Purpose: Publish a redacted Code Mode result with its committed message and usage.
// Pattern: One completion boundary for successful, interrupted and failed scripts.
// Usage: executeCode calls finishCode after host effects settle.
// Related: internal/agent/run/codemode.go, internal/agent/run/code_projection.go.
package run

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (s *execution) finishCode(ctx context.Context, state *codeExecution, value json.RawMessage, status string, cause error) error {
	if len(value) == 0 {
		value = json.RawMessage(`null`)
	}
	value, err := redaction.RedactJSON(value, s.runner.Redact)
	if err != nil {
		return errors.Join(errRuntimeRecord, err)
	}
	if len(state.console) > 0 {
		original := state.console
		state.console, err = redaction.RedactJSON(original, s.runner.Redact)
		if !bytes.Equal(original, state.console) {
			// Byte offsets refer to the unmasked stream only.
			state.stdoutSegments = nil
		}
		if err != nil {
			return errors.Join(errRuntimeRecord, err)
		}
	}
	var failure string
	if cause != nil {
		failure = toolapi.Excerpt(s.runner.Redact(cause.Error()), codemode.MaxErrorBytes)
		s.result.HadToolFailure = s.result.HadToolFailure || !state.coordination && !errors.Is(cause, context.Canceled)
	}
	if cause == nil && status == "completed" && state.lastFailure == nil {
		state.identifyRead(value)
	}
	allowance := toolapi.OutputRoom(ctx, codemode.MaxResultBytes)
	view := resultView{sources: state.verbatim, redact: s.runner.Redact, room: allowance, total: len(value) + len(state.console)}
	var fallback *codeFallback
	if state.returnStatus == "undefined" && status == "completed" && cause == nil && state.lastFailure == nil && len(state.console) > 0 {
		// Saved sources and committed paths cover intermediate reads. Keep process alerts.
		state.observations = append(state.observations, state.commandAlerts...)
		state.fallback = codeFallback{}
	} else if state.returnStatus == "undefined" || status == "needs_model" {
		failed := cause != nil || state.lastFailure != nil || len(state.commandAlerts) > 0
		view.total = len(state.console)
		for i := range state.fallback.pending {
			view.total += len(state.fallback.pending[i].Value)
		}
		if err := state.previewFallback(ctx, view, !failed && status == "completed"); err != nil {
			return errors.Join(errRuntimeRecord, err)
		}
		if !failed && status == "completed" && len(state.observations) == 0 {
			if err := state.fallback.previewBatch(allowance); err != nil {
				return errors.Join(errRuntimeRecord, err)
			}
		} else if failed && state.fallback.held > allowance {
			for i := range state.fallback.pending {
				o := &state.fallback.pending[i]
				if o.Saved != "" && o.readPath != "" {
					o.Value = json.RawMessage(`{"saved":true}`)
				}
			}
		}
		if err := state.fallback.flush(); err != nil {
			return errors.Join(errRuntimeRecord, err)
		}
		if len(state.fallback.Outputs) != 0 || state.fallback.Truncated {
			fallback = &state.fallback
		}
	} else {
		state.fallback = codeFallback{}
	}
	advice := ""
	if state.repeated >= 3 {
		advice = "The same operation returned the same result. Use the available result or change strategy."
	} else if state.problem != nil && state.problem.Phase == "javascript" && state.completed > 0 &&
		state.lastFailure == nil && s.checkpoint.Observation != "" {
		// A script can throw after a successful call. Keep its latest redacted
		// receipt without restoring raw files or command output.
		advice = "Last completed operation: " + toolapi.Excerpt(s.checkpoint.Observation, 512)
	}
	// Fallback observations are paired with their own refs in completion order.
	// The separate list for an explicit return follows invocation order.
	if (state.returnStatus == "value" || len(state.console) > 0) && len(state.invocationRefs) > 1 {
		state.sources = state.sources[:0]
		for _, seq := range state.invocationRefs {
			if seq > 0 {
				state.sources = append(state.sources, toolapi.HistoryCall(seq))
			}
		}
	}
	refs := state.sources
	if fallback != nil && !fallback.Truncated {
		refs = nil
	}
	stats := &runrecord.CodeStats{Status: status, ReturnStatus: state.returnStatus, Calls: state.calls, Completed: state.completed}
	visibleStatus, completed := status, state.completed
	if status == "completed" && state.lastFailure == nil {
		visibleStatus, completed = "", 0
	}
	if state.returnStatus == "undefined" && (len(state.console) > 0 || fallback != nil) {
		value = nil
	}
	envelope := struct {
		Refs      []string          `json:"saved_outputs,omitempty"`
		Console   json.RawMessage   `json:"console,omitempty"`
		Written   []string          `json:"written_files,omitempty"`
		Completed int               `json:"completed_calls,omitempty"`
		Problem   *codemode.Problem `json:"problem,omitempty"`
		Advice    string            `json:"advice,omitempty"`
		Status    string            `json:"status,omitempty"`

		Result  json.RawMessage `json:"result,omitempty"`
		Sources []string        `json:"sources,omitempty"`
		Error   string          `json:"error,omitempty"`

		NotExecuted     []operationLabel  `json:"not_executed,omitempty"`
		Observations    []codeObservation `json:"observations,omitempty"`
		LastToolFailure *codeObservation  `json:"last_tool_failure,omitempty"`
		Fallback        *codeFallback     `json:"fallback,omitempty"`
	}{refs, state.console, state.written, completed, state.problem, advice, visibleStatus, value, nil, failure, state.notExecuted, state.observations, state.lastFailure, fallback}
	body, err := json.Marshal(envelope)
	if err != nil {
		return errors.Join(errRuntimeRecord, err)
	}
	event := runrecord.Event{Kind: "tool_succeeded", Call: &state.call, CallID: state.call.ID, Output: body, Effect: state.delivery, CodeStats: stats, History: state.history, Text: "Code " + status}
	if state.toolRejected {
		// Preserve the inner reason and never count the enclosing script a second time.
		event.Kind, event.Text = "tool_interrupted", "Code stopped by a failed tool call"
		if state.coordination {
			event.Text = "Code paused for updated work or instructions"
		}
	} else if cause != nil {
		event.Kind, event.Text = "tool_failed", failure
		event.ErrorCode = faults.Code(cause)
		if errors.Is(cause, context.Canceled) {
			event.Kind = "tool_interrupted"
		}
	}
	checkpoint, err := s.checkpointEvent()
	if err != nil {
		return err
	}
	message := modelapi.Message{ID: state.messageID, Role: "tool", ToolCallID: state.call.ID, ToolName: codemode.Name, Images: state.images}
	state.projectResult(&message, body, allowance, status, cause)
	omitted := message.Content != ""
	// Preserve the journal and explicit History recovery. A preview must also
	// improve on any smaller receipt already chosen for an oversized result.
	if status == "completed" && cause == nil && state.lastFailure == nil && !state.toolRejected &&
		len(state.commandAlerts) == 0 && len(state.images) == 0 && len(state.observations) == 0 {
		short := view.project(ctx, value)
		log := view.projectConsole(ctx, state.console, state.stdoutSegments)
		if short != nil {
			envelope.Result = short
		}
		if log != nil {
			envelope.Console = log
		}
		// Source IDs describe provenance without proposing the next action.
		// Truncated displays keep their direct recovery expressions.
		passive := len(refs) > 0 && fallback == nil && len(state.written) == 0 && (short == nil && log == nil || state.verbatim.complete())
		if short != nil || log != nil || passive {
			if passive {
				envelope.Refs = nil
				for _, seq := range state.invocationRefs {
					if seq > 0 {
						envelope.Sources = append(envelope.Sources, toolapi.HistoryRef(seq))
					}
				}
			}
			if projected, err := json.Marshal(envelope); err == nil && len(projected) < len(body) &&
				(message.Content == "" || len(projected) < len(message.Content)) {
				message.Content = string(projected)
				omitted = !passive
			}
		}
	}
	if omitted || state.fallback.Truncated || state.returnStatus == "undefined" && state.observedBytes > allowance && !state.verbatim.complete() {
		state.evidence.ReadKey = nil
		state.evidence.ReadParts = nil
	}
	hasSources := len(state.sources) > 0 && (len(state.written) > 0 || len(state.evidence.Reads) > 0 || len(state.evidence.Checks) > 0)
	if cause == nil && state.lastFailure == nil && (hasSources || state.evidence.ReadKey != nil) {
		// Explicit script values and console output may be computed from their
		// sources. Only automatically assembled observations can be retired
		// using inner references alone.
		if state.returnStatus == "undefined" && len(state.console) == 0 && len(state.commandAlerts) == 0 {
			state.evidence.Sources = state.sources
		}
		state.evidence.Writes = state.written
		message.Evidence = &state.evidence
	}
	if message.Content == "" {
		message.Content = string(body)
	}
	message.AcknowledgesInput = cause == nil
	message.CompactScript = status == "completed" && cause == nil && state.lastFailure == nil &&
		len(state.written) > 0 && len(state.commandAlerts) == 0 && len(state.observations) == 0 &&
		len(state.call.Arguments) > max(allowance, toolapi.InlineEvidenceBytes)
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.save(recordCtx, message, event, checkpoint); err != nil {
		return err
	}
	if status == "completed" && cause == nil && state.lastFailure == nil {
		s.acknowledgeCompletions(state.completions)
	}
	if message.AcknowledgesInput {
		s.acknowledgeObservations(state.observedThrough)
	}
	if err := s.emit(event); err != nil && !(ctx.Err() != nil && errors.Is(err, ctx.Err())) {
		return errors.Join(errRuntimeRecord, err)
	}
	return nil
}
