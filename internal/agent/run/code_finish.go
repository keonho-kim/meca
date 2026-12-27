// Purpose: Publish a redacted Code Mode result with its committed message and usage.
// Pattern: One completion boundary for successful, interrupted and failed scripts.
// Usage: executeCode calls finishCode after host effects settle.
// Related: internal/agent/run/codemode.go, internal/agent/run/code_projection.go.
package run

import (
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
		state.console, err = redaction.RedactJSON(state.console, s.runner.Redact)
		if err != nil {
			return errors.Join(errRuntimeRecord, err)
		}
	}
	var failure string
	if cause != nil {
		failure = excerpt(s.runner.Redact(cause.Error()), codemode.MaxErrorBytes)
		s.result.HadToolFailure = s.result.HadToolFailure || !state.coordination && !errors.Is(cause, context.Canceled)
	}
	if cause == nil && status == "completed" && state.lastFailure == nil {
		state.identifyRead(value)
	}
	var fallback *codeFallback
	if state.returnStatus == "undefined" && status == "completed" && cause == nil && state.lastFailure == nil && len(state.console) > 0 {
		// Saved sources and committed paths cover intermediate reads. Keep process alerts.
		state.observations = append(state.observations, state.commandAlerts...)
		state.fallback = codeFallback{}
	} else if state.returnStatus == "undefined" || status == "needs_model" {
		if cause == nil && status == "completed" {
			state.fallback.previewCommands(ctx, s.runner.Redact)
		}
		failed := cause != nil || state.lastFailure != nil || len(state.commandAlerts) > 0
		if !failed && status == "completed" && len(state.observations) == 0 {
			if err := state.fallback.previewBatch(); err != nil {
				return errors.Join(errRuntimeRecord, err)
			}
		} else if failed && state.fallback.held > inlineOutputBytes {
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
		advice = "Last completed operation: " + excerpt(s.checkpoint.Observation, 512)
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
	body, err := json.Marshal(struct {
		Refs      []string          `json:"saved_outputs,omitempty"`
		Console   json.RawMessage   `json:"console,omitempty"`
		Written   []string          `json:"written_files,omitempty"`
		Completed int               `json:"completed_calls,omitempty"`
		Problem   *codemode.Problem `json:"problem,omitempty"`
		Advice    string            `json:"advice,omitempty"`
		Status    string            `json:"status,omitempty"`

		Result json.RawMessage `json:"result,omitempty"`
		Error  string          `json:"error,omitempty"`

		NotExecuted     []operationLabel  `json:"not_executed,omitempty"`
		Observations    []codeObservation `json:"observations,omitempty"`
		LastToolFailure *codeObservation  `json:"last_tool_failure,omitempty"`
		Fallback        *codeFallback     `json:"fallback,omitempty"`
	}{refs, state.console, state.written, completed, state.problem, advice, visibleStatus, value, failure, state.notExecuted, state.observations, state.lastFailure, fallback})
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
	state.projectResult(&message, body, status, cause)
	if message.Content != "" || state.fallback.Truncated || state.returnStatus == "undefined" && state.observedBytes > inlineOutputBytes {
		state.evidence.ReadKey = nil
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
		len(state.call.Arguments) > toolapi.InlineEvidenceBytes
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
