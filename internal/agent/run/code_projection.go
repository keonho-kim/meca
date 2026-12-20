// Purpose: Keep selected findings in dialogue and bound bulk results without changing the journal.
// Pattern: One projection at the Code Mode return boundary, independent of call order.
// Usage: finishCode saves the original event alongside the projected tool message.
// Related: internal/agent/run/codemode.go, internal/agent/run/code_history.go.
package run

import (
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

const (
	inlineOutputBytes = 32 << 10
)

// Format recovery expressions only when the model needs them.
func (c *codeExecution) lookups() []string {
	refs := make([]string, len(c.sources))
	for i, seq := range c.sources {
		refs[i] = tool.HistoryCall(seq)
	}
	return refs
}

func (c *codeExecution) projectResult(m *model.Message, body []byte, status string, cause error) {
	if cause != nil || c.lastFailure != nil || len(c.commandAlerts) > 0 {
		return
	}
	if len(m.Images) > 0 {
		c.retireAfterDecision(m)
		return
	}
	if status != "completed" || len(c.observations) > 0 || c.fallback.Truncated {
		return
	}
	// An explicit return or console output is the script's selected evidence.
	// Raw automatic observations and images last until the next completed decision.
	explicit := c.returnStatus == "value" || len(c.console) > 0
	if !explicit {
		c.retireAfterDecision(m)
	}
	if len(body) <= inlineOutputBytes || !c.bulk || len(c.written) > 0 {
		return
	}
	short, err := json.Marshal(struct {
		Refs    []string `json:"saved_outputs"`
		Preview string   `json:"preview"`
	}{c.lookups(), resultPreview(body)})
	if err == nil && len(short) < len(body) {
		m.Content = string(short)
		m.TransientObservation = false
		m.ObservationReceipt = ""
	}
}

func (c *codeExecution) retireAfterDecision(m *model.Message) {
	m.TransientObservation = c.paged
	if c.paged && len(c.sources) > 0 {
		refs, _ := json.Marshal(c.lookups())
		m.ObservationReceipt = `{"read":true,"saved_outputs":` + string(refs) + "}"
	}
}

func resultPreview(body []byte) string {
	if len(body) <= inlineOutputBytes {
		return string(body)
	}
	return codemode.PreviewEdges(body, body, inlineOutputBytes/8)
}
