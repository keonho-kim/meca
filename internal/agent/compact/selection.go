// Purpose: Decide whether the visible prefix justifies one paid summary.
// Pattern: Projection-aware maintenance policy.
// Usage: Controller.refresh before and after reading the eligible journal range.
// Related: internal/agent/compact/controller.go, internal/agent/context/archive.go.
package compact

import (
	"context"
	"strings"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/media/imagefile"
)

// Use the visible message lengths from this decision. The durable size
// includes scripts, retired observations and other non-prompt metadata.
func (c *Controller) tailBoundary(ctx context.Context, through int64, target int) (int64, error) {
	if store, ok := c.Repository.(interface {
		ProjectedBoundary(context.Context, string, int64, int, func(int) (int, bool)) (int64, error)
	}); ok && target > 0 && c.ProjectedTail != nil {
		return store.ProjectedBoundary(ctx, c.Session, through, target, c.ProjectedTail)
	}
	return c.Repository.CompactionBoundary(ctx, c.Session, through, target)
}

// Count the messages in the eligible range, then measure only what is
// still in the prompt. Stored originals can be much larger than receipts.
func (c *Controller) visiblePrefix(ctx context.Context, boundary int64) (int64, bool, error) {
	if c.ProjectedSpan == nil {
		return 0, false, nil
	}
	store, ok := c.Repository.(interface {
		CompactionSpan(context.Context, string, int64, int64) (int, error)
	})
	if !ok {
		return 0, false, nil
	}
	count, err := store.CompactionSpan(ctx, c.Session, c.memory.Through, boundary)
	if err != nil {
		return 0, false, err
	}
	visible, ok := c.ProjectedSpan(count)
	return visible, ok, nil
}

func (c *Controller) collect(ctx context.Context, next *Memory, boundary int64, sources *sourceBuffer) error {
	if next.Pinned != 0 {
		old, err := c.Pinned(ctx)
		if err != nil {
			return err
		}
		if old != c.ActiveRequest {
			// Older pinned instructions remain in their source journal. A single
			// archived request cannot crowd every later instruction out of the packet.
			if err := sources.addArchived(imagefile.HistoricalCaption(old), c.Redact); err != nil {
				return err
			}
			next.Pinned = 0
		}
	}
	cursor := next.Through
	for cursor < boundary {
		if err := ctx.Err(); err != nil {
			return err
		}
		records, through, err := c.Repository.MemoryRecords(ctx, c.Session, cursor, boundary)
		if err != nil {
			return err
		}
		if through <= cursor || through > boundary {
			return faults.Errorf(diagcatalog.CompactInvalidCompactionSourceCursor)
		}
		for _, record := range records {
			// The active request is pinned by context.Build outside the memo.
			if record.Role == "user" && record.Text == c.ActiveRequest {
				next.Pinned = record.Sequence
				continue
			}
			if record.Role == "user" {
				record.Text = imagefile.HistoricalCaption(record.Text)
			}
			if err := sources.add(record, c.Redact); err != nil {
				return err
			}
		}
		cursor = through
	}

	return nil
}

// A small, complete set of receipts sometimes replaces a much larger script
// transcript. Keep those exact records locally when that alone frees most
// of the prefix. Never re-label a selected subset as a complete record.
func (b *sourceBuffer) fitsLocally(previous string, visible int64, maxBytes, window int) bool {
	size := len(previous) + b.bytes
	return !b.clipped && b.omitted == 0 && int64(size)*4 <= visible && size <= min(maxBytes, window*summaryPercent/100)
}

func (b *sourceBuffer) memo(previous string) string {
	var out strings.Builder
	out.Grow(len(previous) + b.bytes)
	out.WriteString(previous)
	for e := b.entries.Front(); e != nil; e = e.Next() {
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		out.Write(e.Value.(sourceEntry).encoded)
	}
	return out.String()
}
