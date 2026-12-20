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
	"slices"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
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
	// A returned skill document already reaches the model, including inside Promise.all.
	if state.skillBytes > 0 && state.returnStatus == "value" {
		// Compare objects using the same escaping as the JSON tool envelopes.
		encoded := value
		if bytes.ContainsAny(value, "<>&\u2028\u2029") {
			var escaped bytes.Buffer
			json.HTMLEscape(&escaped, value)
			encoded = escaped.Bytes()
		}
		state.observations = slices.DeleteFunc(state.observations, func(o codeObservation) bool {
			return len(o.Value) <= len(encoded) && bytes.Contains(encoded, o.Value)
		})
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
		s.result.HadToolFailure = s.result.HadToolFailure || !errors.Is(cause, context.Canceled)
	}
	var fallback *codeFallback
	if state.returnStatus == "undefined" && status == "completed" && len(state.console) > 0 {
		// Console output is intentional. Keep actionable receipts, not intermediate payloads.
		state.observations = append(state.observations, state.commandAlerts...)
		state.fallback = codeFallback{}
	} else if state.returnStatus == "undefined" || status == "needs_model" {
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
	var refs []string
	if cause != nil || state.lastFailure != nil || len(state.commandAlerts) > 0 || state.fallback.Truncated {
		refs = state.lookups()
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

		NotExecuted     []string          `json:"not_executed,omitempty"`
		Observations    []codeObservation `json:"observations,omitempty"`
		LastToolFailure *codeObservation  `json:"last_tool_failure,omitempty"`
		Fallback        *codeFallback     `json:"fallback,omitempty"`
	}{refs, state.console, state.written, completed, state.problem, advice, visibleStatus, value, failure, state.notExecuted, state.observations, state.lastFailure, fallback})
	if err != nil {
		return errors.Join(errRuntimeRecord, err)
	}
	event := runrecord.Event{Kind: "tool_succeeded", Call: &state.call, CallID: state.call.ID, Output: body, CodeStats: stats, History: state.history, Text: "Code " + status}
	if state.toolRejected {
		// The inner call owns the failure. Its rejection stopped this script.
		event.Kind, event.Text = "tool_interrupted", "Code stopped by a failed tool call"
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
	if message.Content == "" {
		message.Content = string(body)
	}
	message.AcknowledgesInput = cause == nil
	message.CompactScript = status == "completed" && cause == nil && len(state.written) > 0 && state.lastFailure == nil
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.save(recordCtx, message, event, checkpoint); err != nil {
		return err
	}
	if message.AcknowledgesInput {
		s.acknowledgeObservations(state.observedThrough)
	}
	if err := s.emit(event); err != nil && !(ctx.Err() != nil && errors.Is(err, ctx.Err())) {
		return errors.Join(errRuntimeRecord, err)
	}
	return nil
}
