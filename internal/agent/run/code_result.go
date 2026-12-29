// Purpose: Deliver committed values to code and retain inputs that need model inspection.
// Pattern: Result projection at the host boundary.
// Usage: acceptResult records effects before making these values available to the script.
// Related: internal/agent/run/action_result.go, internal/agent/run/codemode.go, internal/agent/run/code_fallback.go.
package run

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (s *execution) acceptCodeResult(v validatedCall, outcome toolapi.Result, cause error, ref *record.EventReference) error {
	op := v.operation()
	content := outcome.Content
	if len(content) == 0 {
		content = json.RawMessage(`null`)
	}
	var err error
	if !v.definition.Native && s.code != nil && cause == nil && !outcome.Failed {
		content = codemode.ExternalOutput(content)
	} else if v.definition.Native && s.code != nil && cause == nil && !outcome.Failed {
		content, err = codemode.ModelOutput(v.call.Name, content)
		if err != nil {
			return err
		}
	}
	content, err = redaction.RedactJSON(content, s.runner.Redact)
	if err != nil {
		return err
	}
	// A stable receipt can represent a new revision.
	observed := content
	if outcome.Skill != nil && outcome.Failure == nil {
		observed = []byte(outcome.Skill.Revision)
	}
	s.observeRepetition(v, op.Action, observed, outcome.Failure)
	state := s.code
	if state != nil {
		if !outcome.Failed && cause == nil {
			state.completed++
			if outcome.ReadPath != "" {
				state.evidence.Reads = append(state.evidence.Reads, s.runner.Redact(outcome.ReadPath))
			}
			if proc := outcome.Process; proc != nil && proc.Status == "exited" && proc.Command != "" {
				// Include the exact accepted arguments (including stdin). A poll
				// identifies one run and cannot supersede another command.
				key := commandKey(s.runner.ProjectRoot, v.call)
				state.evidence.Checks = append(state.evidence.Checks, model.CheckResult{Key: key, Exit: proc.ExitCode})
			}
			if (v.call.Name == "delegate" || v.call.Name == "resume_task") && s.runner.Delegation != nil {
				state.delegated = true
			}
			for _, change := range outcome.Changes {
				if toolapi.FileMutation(change.Action) {
					state.written = append(state.written, s.runner.Redact(change.Path))
					state.fallback.supersede(change.Path)
				}
			}
		}
		state.paged = state.paged || toolapi.IsPagedObservation(v.call.Name)
		reply := codemode.Reply{Value: content}
		if outcome.Failure != nil {
			reply.Error = s.runner.Redact(outcome.Failure.Error())
		}
		if cause != nil {
			reply.Error = s.runner.Redact(cause.Error())
		}
		reply.Error = toolapi.Excerpt(reply.Error, codemode.MaxErrorBytes)
		state.replies[v.call.ExecutionKey()] = reply
		if reply.Error != "" && (state.lastFailure == nil || outcome.Failure == nil || outcome.Failure.Code != diag.BatchNotExecuted) {
			failureContent := content
			limit := codemode.MaxResultBytes
			if s.context.resultAllowance >= 0 {
				limit = min(limit, max(codemode.MaxErrorBytes, s.context.resultAllowance))
			}
			if len(failureContent) > limit {
				failureContent, _ = json.Marshal(map[string]any{"execution_id": v.call.ExecutionID, "excerpt": toolapi.Excerpt(string(content), limit)})
			}
			failure := outcome.Failure
			if failure != nil {
				copy := *failure
				copy.Detail = toolapi.Excerpt(copy.Detail, codemode.MaxErrorBytes)
				copy.Next = toolapi.Excerpt(copy.Next, codemode.MaxErrorBytes)
				failure = &copy
			}
			body, err := json.Marshal(struct {
				Failure *faults.Failure `json:"failure"`
				Output  json.RawMessage `json:"output"`
			}{failure, failureContent})
			if err != nil {
				return err
			}
			state.coordination = failure != nil && diag.IsCoordination(failure.Code)
			state.lastFailure = &codeObservation{operationLabel: op, Value: body, Source: outcome.Source}
		}
		code := faults.Code(cause)
		if outcome.Failure != nil && diag.Priority(outcome.Failure.Code) >= diag.Priority(code) {
			code = outcome.Failure.Code
		}
		if diag.Semantic(code) == diag.PermissionDenied || diag.Semantic(code) == diag.IntegrityFailed || diag.Semantic(code) == diag.PersistenceFailed {
			state.terminal = cause
			if state.terminal == nil {
				state.terminal = outcome.Failure
			}
		}
		if outcome.Failure != nil && outcome.Failure.Code == diag.InstructionChanged {
			state.steered = true
		}
	}
	if cause != nil || outcome.Failed {
		return nil
	}
	var source string
	if state != nil && ref != nil && ref.Sequence > 0 {
		source = toolapi.HistoryCall(ref.Sequence)
		if len(outcome.Images) == 0 && outcome.Await == nil {
			state.remember(content, source, outcome.Process)
		}
	}
	// The original page can be returned directly even if no fallback is needed.
	if v.continuation && len(outcome.Images) == 0 {
		return nil
	}
	if source != "" {
		state.sources = append(state.sources, source)
		if !v.continuation && v.sourceSlot < len(state.invocationRefs) {
			state.invocationRefs[v.sourceSlot] = ref.Sequence
		}
		state.observedBytes += len(content)
		if v.definition.Native && v.call.Name == "wait_command" {
			s.linkCompletion(outcome.Process, content, source)
		}
	}
	if state != nil && (outcome.Await != nil || len(outcome.Images) != 0) {
		if outcome.Await != nil {
			state.awaitName = v.call.Name
			state.await = outcome.Await
			state.awaitIndex = len(state.observations)
		}
		state.observations = append(state.observations, codeObservation{operationLabel: op, Value: content, Source: outcome.Source})
		state.images = append(state.images, outcome.Images...)
	} else if state != nil {
		if p := outcome.Process; p != nil && (p.Status != "exited" || p.ExitCode != 0) {
			var exit *int
			if !toolapi.CommandActive(p.Status) {
				exit = &p.ExitCode
			}
			receipt, err := json.Marshal(codemode.OK(struct {
				ID    string `json:"id"`
				State string `json:"state"`
				Exit  *int   `json:"exitCode,omitempty"`
			}{p.CommandID, p.Status, exit}))
			if err != nil {
				return err
			}
			state.commandAlerts = append(state.commandAlerts, codeObservation{operationLabel: op, Value: receipt})
		}
		o := codeObservation{operationLabel: op, Value: content, Source: outcome.Source, Saved: source}
		if source != "" {
			o.sequence = ref.Sequence
			o.readPath = outcome.ReadPath
			o.sourceSlot = v.sourceSlot
			if o.readPath != "" {
				o.readKey = callSignature(o.readPath, v.call.Arguments, content)
			}
		}
		return state.fallback.collect(o)
	}
	return nil
}

func commandKey(root string, call toolapi.Call) string {
	h := sha256.New()
	h.Write([]byte(root))
	h.Write([]byte{0})
	h.Write([]byte(call.Name))
	h.Write([]byte{0})
	h.Write(call.Arguments)
	var digest [sha256.Size]byte
	return hex.EncodeToString(h.Sum(digest[:0])[:16])
}
