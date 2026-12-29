// Purpose: Retain complete recent native message groups while selecting an older compaction prefix.
// Pattern: Paged repository projection.
// Usage: Compaction reads metadata pages and hydrates only the recent messages needed for its tail.
// Related: internal/storage/history/boundary.go, internal/storage/sqlite/record_page.go.
package sqlite

import (
	"context"

	json "github.com/goccy/go-json"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func (s *Store) CompactionBoundary(ctx context.Context, session string, through int64, keepBytes int) (int64, error) {
	return s.ProjectedBoundary(ctx, session, through, keepBytes, nil)
}

// ProjectedBoundary consumes only the recent metadata pages needed to retain
// complete groups. Sessions without a live projection use stored sizes.
func (s *Store) ProjectedBoundary(ctx context.Context, session string, through int64, keepBytes int, projected func(int) (int, bool)) (boundary int64, err error) {
	if err := s.checkSession(session); err != nil {
		return 0, err
	}
	if through < 0 || keepBytes < 0 {
		return 0, faults.Errorf(diagcatalog.SqliteInvalidCompactionTailBounds)
	}
	completed, err := s.lastCompletedDecision(ctx, through)
	if err != nil {
		return 0, err
	}
	pin, pinErr := s.unreadObservationBoundary(ctx, through, completed)
	if pinErr != nil {
		return 0, pinErr
	}
	defer func() {
		if err == nil {
			boundary = min(boundary, pin)
		}
	}()
	if keepBytes == 0 {
		return through, nil
	}
	selection := history.TailSelection{Target: keepBytes, Minimum: projected != nil}
	offset := 0
	fields := map[string]bool{"role": true, "calls": true, "tool_call_id": true, "tool_name": true, "incomplete": true}
	before := through + 1
	for {
		page, err := s.decisionPage(ctx, completed, before, true)
		if err != nil {
			return 0, err
		}
		if len(page) == 0 {
			return 0, nil
		}
		for _, record := range page {
			body := record.body
			// Detached scripts cannot affect pairing. Only a failed legacy edit
			// needs the path inside the matching call's original arguments.
			if selection.NeedsArguments() && len(record.refs) > 2 {
				body, err = s.unpackRecord(ctx, record, fields)
				if err != nil {
					return 0, err
				}
			}
			var meta struct {
				Role       string      `json:"role"`
				ToolCallID string      `json:"tool_call_id"`
				ToolName   string      `json:"tool_name"`
				Calls      []tool.Call `json:"calls"`
			}
			if err := json.Unmarshal(body, &meta); err != nil {
				return 0, err
			}
			message := modelapi.Message{Role: meta.Role, ToolName: meta.ToolName, ToolCallID: meta.ToolCallID, Calls: meta.Calls}
			if message.ToolName == "edit_file" {
				body, err := s.unpackRecord(ctx, record, map[string]bool{"content": true})
				if err != nil {
					return 0, err
				}
				if err := json.Unmarshal(body, &message); err != nil {
					return 0, err
				}
			}
			size := record.size
			if projected != nil {
				if visible, ok := projected(offset); ok {
					size = visible
				}
				offset++
			}
			if boundary, ready := selection.Keep(record.sequence, size, message); ready {
				return boundary, nil
			}
			before = record.sequence
		}
	}
}

// CompactionSpan maps a timeline range to the prefix of the model projection.
// The projection owns its byte count. No message body needs to be read here.
func (s *Store) CompactionSpan(ctx context.Context, session string, after, through int64) (int, error) {
	if err := s.checkSession(session); err != nil {
		return 0, err
	}
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM timeline WHERE kind='message' AND sequence>? AND sequence<=?", after, through).Scan(&count)
	return count, err
}
