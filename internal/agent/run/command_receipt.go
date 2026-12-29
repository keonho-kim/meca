// Purpose: Deliver a completion that raced a successful command wait only once.
// Pattern: Decision-local receipt substitution after the consuming script commits.
// Usage: The serial code dispatcher links unobserved completions to verified wait results.
// Related: internal/agent/run/commands.go, internal/agent/run/code_finish.go.
package run

import (
	"context"
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	"github.com/keonho-kim/meca/internal/tools/rtk"
)

type commandReceipt struct {
	position int
	content  string
}

// A terminal wait can read the same archived value as an automatic completion
// that arrived during generation. Compare the full masked result including its
// command ID. Previously delivered context and pending or failed jobs stay intact.
func (s *execution) linkCompletion(process *tool.ProcessOutcome, body []byte, ref string) {
	if process == nil || process.Status != "exited" || process.ExitCode != 0 || process.Truncated || process.CommandID == "" {
		return
	}
	for i := s.code.observedThrough; i < len(s.context.messages); i++ {
		m := &s.context.messages[i]
		if m.Role != "system" || m.ToolName != "execute_command" || m.Content != string(body) {
			continue
		}
		receipt, err := json.Marshal(struct {
			ID    string `json:"id"`
			Exit  int    `json:"exitCode"`
			Saved string `json:"saved_output"`
		}{s.runner.Redact(process.CommandID), process.ExitCode, ref})
		if err == nil && len(receipt) < len(body) {
			s.code.completions = append(s.code.completions, commandReceipt{i, string(receipt)})
		}
		return
	}
}

func (s *execution) acknowledgeCompletions(receipts []commandReceipt) {
	for _, r := range receipts {
		m := &s.context.messages[r.position]
		s.context.historyBytes += int64(len(r.content) - len(m.Content))
		m.Content = r.content
		s.context.projection.ForgetMessage(r.position)
	}
}

func (s *execution) canPreviewCommand(body string, event *record.Event) bool {
	if event.Kind != "command_finished" || event.Operation == nil || event.Operation.Status != "tool_succeeded" || len(body) < rtk.MinBytes || len(body) > codemode.MaxFallbackBytes {
		return false
	}
	p := event.Operation.Process
	_, readable := s.runner.Journal.(tool.HistoryReader)
	return readable && s.runner.NewChunkMask != nil && p != nil && p.Status == "exited" && p.ExitCode == 0 && !p.Truncated
}

// Let an explicit wait consume a racing completion first. Only the in-memory
// request gets a preview, and only after the output has a durable address.
func (s *execution) previewCompletions(ctx context.Context) {
	from := s.commandPreviewFrom
	if from == 0 {
		return
	}
	s.commandPreviewFrom = 0
	for i := from - 1; i < len(s.context.messages); i++ {
		m := &s.context.messages[i]
		if m.Role != "system" || m.ToolName != "execute_command" || m.ResultSequence <= 0 || len(m.Content) < rtk.MinBytes {
			continue
		}
		var projection codeExecution
		raw := []byte(m.Content)
		projection.remember(raw, tool.HistoryCall(m.ResultSequence), nil)
		room := codemode.MaxResultBytes
		if s.context.resultAllowance > 0 {
			room = min(room, s.context.resultAllowance)
		}
		view := resultView{projection.verbatim, s.runner.Redact, room, len(raw)}
		filtered := view.project(ctx, raw)
		if len(filtered) == 0 || len(filtered) >= len(raw) {
			continue
		}
		if projection.verbatim.complete() {
			display, err := json.Marshal(struct {
				Response json.RawMessage `json:"response"`
				Ref      string          `json:"ref"`
			}{filtered, tool.HistoryRef(m.ResultSequence)})
			if err != nil || len(display) >= len(raw) {
				continue
			}
			filtered = display
		}
		s.acknowledgeCompletions([]commandReceipt{{i, string(filtered)}})
	}
}
