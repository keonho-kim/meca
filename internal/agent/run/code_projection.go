// Purpose: Keep selected findings in dialogue and bound bulk results without changing the journal.
// Pattern: One projection at the Code Mode return boundary, independent of call order.
// Usage: finishCode saves the original event alongside the projected tool message.
// Related: internal/agent/run/codemode.go, internal/agent/run/code_history.go.
package run

import (
	"crypto/sha256"
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

const inlineOutputBytes = tool.InlineOutputBytes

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
	if explicit {
		// Only known original spans may be replaced inside a selected result.
		// A large input alone says nothing about the value computed from it.
		return
	}
	if len(c.written) == 0 || c.paged && len(c.sources) > 0 {
		c.retireAfterDecision(m)
	}
	if len(body) <= inlineOutputBytes || c.observedBytes <= inlineOutputBytes {
		return
	}
	short, err := c.receipt(false, resultPreview(body))
	if err == nil && len(short) < len(body) {
		m.Content = short
	}
}

func (c *codeExecution) receipt(read bool, preview string) (string, error) {
	body, err := json.Marshal(struct {
		Read    bool     `json:"read,omitempty"`
		Refs    []string `json:"saved_outputs"`
		Written []string `json:"written_files,omitempty"`
		Preview string   `json:"preview,omitempty"`
	}{read, c.sources, c.written, preview})
	return string(body), err
}

func (c *codeExecution) retireAfterDecision(m *model.Message) {
	m.TransientObservation = c.paged
	if c.paged && len(c.sources) > 0 {
		m.ObservationReceipt, _ = c.receipt(true, "")
	}
}

func resultPreview(body []byte) string {
	if len(body) <= inlineOutputBytes {
		return string(body)
	}
	return codemode.PreviewEdges(body, body, inlineOutputBytes/8)
}

// Only a complete, pure read batch is eligible. Include the final selected
// value so two calculations over the same source cannot alias one another.
// The VM and journal always receive the fresh originals.
func (c *codeExecution) identifyRead(value []byte) {
	if len(c.console) > 0 || c.fallback.Truncated || c.paged || len(c.observations) > 0 {
		return
	}
	// Different scripts can select the same result from the same saved pages.
	if h := c.history; h != nil {
		for i := range c.fallback.pending {
			if c.fallback.pending[i].Tool != "history" {
				return
			}
		}
		if c.recall != nil && c.calls == 0 && h.Lists == 0 && h.Failed == 0 && c.returnStatus == "value" && len(value) > tool.InlineEvidenceBytes {
			*c.recall = callSignature("history", c.recall[:], value)
			c.evidence.ReadKey = c.recall
		}
		return
	}
	pending := c.fallback.pending
	if len(pending) == 0 || c.calls != len(pending) || len(c.evidence.Reads) != len(pending) {
		return
	}
	if c.returnStatus == "value" && len(value) <= tool.InlineEvidenceBytes || c.returnStatus == "undefined" && c.fallback.held <= tool.InlineEvidenceBytes {
		return
	}
	h := sha256.New()
	for i := range pending {
		r := &pending[i]
		if r.readPath == "" || r.Saved == "" {
			return
		}
		h.Write(r.readKey[:])
	}
	h.Write([]byte(c.returnStatus))
	h.Write(value)
	key := new([32]byte)
	h.Sum(key[:0])
	c.evidence.ReadKey = key
}
