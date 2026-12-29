// Purpose: Release retired bodies when retaining both them and their receipts blocks admission.
// Pattern: Execution-owned journal projection, with no mutation of persisted originals.
// Usage: The serial owner calls ReleaseReceipts before retrying a failed reservation.
// Related: internal/agent/context/archive.go, internal/agent/run/context_memory.go.
package context

import "github.com/keonho-kim/meca/internal/agent/model"

// ReleaseReceipts can discard only content already replaced in a model
// request by its own durable recovery reference. Leave the current result,
// uncommitted work, visible originals and incomplete groups intact.
func (p *Projection) ReleaseReceipts(messages []model.Message) int64 {
	if !p.journal || len(messages) < len(p.entries) {
		return 0
	}
	var released int64
	for i := p.archived; i+1 < p.valid; i++ {
		e, m := &p.entries[i], &messages[i]
		if !e.paired || m.Role != "tool" || m.ResultSequence <= 0 || !m.AcknowledgesInput || m.TransientObservation || len(m.Images) > 0 || e.reason != "" {
			continue
		}
		receipt := e.condensed
		if receipt == "" && e.group != nil {
			receipt = e.group.receipt
		}
		if receipt == "" || len(receipt) >= min(len(m.Content), len(e.message.Content)) || e.visibleBytes != e.bytes-len(e.message.Content)+len(receipt) {
			continue
		}
		// Projected facts continue to describe effects. A receipt cannot serve
		// as a fresh selection, even if another script later reads the same file.
		released += int64(len(m.Content) - len(receipt))
		m.Content = receipt
		if m.Evidence != nil {
			facts := *m.Evidence
			facts.ReadKey, facts.ReadParts = nil, nil
			m.Evidence = &facts
		}
	}
	if released > 0 {
		*p = Projection{cache: p.cache}
	}
	return released
}
