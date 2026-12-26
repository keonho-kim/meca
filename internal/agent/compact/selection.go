// Purpose: Decide whether the visible prefix justifies one paid summary.
// Pattern: Projection-aware maintenance policy.
// Usage: Controller.refresh before and after reading the eligible journal range.
// Related: internal/agent/compact/controller.go, internal/agent/context/archive.go.
package compact

import (
	"context"
	"strings"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/media/imagefile"
)

// A model window is a safety ceiling, not a target for replaying old observations.
// Allow a summary-sized slice of evidence in addition to required instructions.
func (b summaryBudget) observations(window int) int {
	return min(b.sourceBytes, max(8192, window*summaryPercent/100))
}

// Prefer the projected prefix over journal size. The latter includes data
// already retired into receipts. Stores without a projection use the byte
// estimate for deferral only, never for publishing a local summary.
func (c *Controller) assess(ctx context.Context, mode compactionMode, boundary int64, b summaryBudget, in modelapi.ContextMeasurement) (visible int64, measured, deferCall bool, err error) {
	if mode == manualCompaction {
		return
	}
	estimator, ok := c.Repository.(interface {
		CompactionSpan(context.Context, string, int64, int64) (int, int64, error)
	})
	if !ok {
		return
	}
	count, bytes, err := estimator.CompactionSpan(ctx, c.Session, c.memory.Through, boundary)
	if err != nil {
		return
	}
	if c.ProjectedSpan != nil {
		visible, measured = c.ProjectedSpan(count)
		if measured {
			bytes = visible
		}
	}
	if mode != thresholdCompaction {
		return
	}
	// A model can return an expanded memo. Do not pay again until a different
	// range becomes eligible. Hard capacity and explicit requests stay available.
	if boundary <= c.unproductiveThrough || (measured && visible == 0) {
		deferCall = true
		return
	}
	if c.KeepPrefix(in.Input, c.contextWindow()) {
		deferCall = c.deferSummary(bytes, b, in)
	}
	return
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
