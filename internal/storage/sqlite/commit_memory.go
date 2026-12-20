// Purpose: Admit large journal transformations before allocating serialized record copies.
// Pattern: Persistence-owned transient-memory estimate.
// Usage: Commit holds this reservation through preparation, encoding and transaction completion.
// Related: internal/storage/sqlite/commit.go, internal/processmemory/transient.go.
package sqlite

import (
	"context"
	"strings"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/content"
)

func reserveJournal(ctx context.Context, records []runrecord.Entry) (func(), error) {
	var bytes int64
	for _, record := range records {
		if m := record.Message; m != nil {
			bytes += int64(m.ContextBytes()-len(m.Content)-len(m.Reasoning))*3 + 1024
			bytes += textWork(m.Content) + textWork(m.Reasoning)
		}
		if e := record.Event; e != nil {
			bytes += textWork(e.Text) + textWork(e.Thinking) + int64(len(e.Output)+len(e.Capture)+len(e.ChangePreview))*3 + 1024
			if e.Call != nil {
				bytes += int64(len(e.Call.Arguments)) * 3
			}
			if c := e.Checkpoint; c != nil {
				bytes += textWork(c.Objective) + int64(len(c.Observation)+len(c.Blocker)+len(c.LastChange)+len(c.ReportReason))*3
				for _, f := range c.Work.Files {
					bytes += int64(len(f.Path)+len(f.Version)+len(f.ObservedRun)+len(f.SourceID)) + 256
				}
			}
		}
	}
	if bytes <= 64<<10 {
		return func() {}, ctx.Err()
	}
	return processmemory.AcquirePayload(ctx, bytes)
}

// Block preparation keeps the caller's text, bounded encoding scratch and
// a small index. Structured payloads can still need a full JSON projection.
func textWork(text string) int64 {
	if len(text) < content.BlockThreshold {
		return int64(len(text)) * 3
	}
	trimmed := strings.TrimSpace(text)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		return int64(len(text)) * 3
	}
	return int64(len(text)) + 2*content.BlockThreshold
}
