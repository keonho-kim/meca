// Purpose: Validate stored continuation memory bounds and text encoding.
// Pattern: Simple Module.
// Usage: The compaction controller and persistence check memory revisions before use.
// Related: internal/agent/compact/types.go, internal/agent/compact/controller.go.
package compact

import (
	"context"
	"unicode/utf8"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (m Memory) Check(maxSummary int) error {
	if m.Pinned < 0 || m.Pinned > m.Through || m.Revision < 0 || m.Through < 0 || m.UsageThrough < 0 || len(m.Markdown) > maxSummary || !utf8.ValidString(m.Markdown) {
		return faults.Errorf(diagcatalog.CompactInvalidCompactionMemory)
	}
	return nil
}

// Pinned restores at most one exact user instruction from its source. Never
// substitute a tool output or a generated summary for an unavailable original.
func (c *Controller) Pinned(ctx context.Context) (string, error) {
	seq := c.memory.Pinned
	if seq == 0 {
		return "", nil
	}
	if c.pinnedText != "" {
		return c.pinnedText, nil
	}
	page, _, err := c.Repository.MemoryRecords(ctx, c.Session, seq-1, seq)
	if err != nil {
		return "", err
	}
	if len(page) != 1 || page[0].Role != "user" || page[0].Sequence != seq {
		return "", faults.Errorf(diagcatalog.CompactInvalidCompactionMemory)
	}
	c.pinnedText = c.Redact(page[0].Text)
	return c.pinnedText, nil
}
