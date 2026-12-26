// Purpose: Deliver a completion that raced a successful command wait only once.
// Pattern: Decision-local receipt substitution after the consuming script commits.
// Usage: The serial code dispatcher links unobserved completions to verified wait results.
// Related: internal/agent/run/commands.go, internal/agent/run/code_finish.go.
package run

import (
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

type commandReceipt struct {
	position int
	content  string
}

// A terminal wait can read the same archived value as an automatic completion
// that arrived during generation. Compare the full masked result including its
// command ID. Previously delivered context and pending or failed jobs stay intact.
func (s *execution) linkCompletion(process *tool.ProcessOutcome, body []byte, ref string) {
	if process == nil || process.Status != "exited" || process.ExitCode != 0 || process.Truncated || process.CommandID == "" || len(body) <= tool.InlineEvidenceBytes {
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
