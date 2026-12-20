// Purpose: Read selected message content and stored observations for history projections.
// Pattern: SQLite projection adapter.
// Usage: Compaction and saved-memory retrieval choose their own message projection.
// Related: internal/storage/sqlite/events.go, internal/storage/sqlite/record_codec.go.
package sqlite

import (
	"context"
	"errors"

	"github.com/keonho-kim/meca/internal/agent/compact"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/content"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func (s *Store) MemoryRecords(ctx context.Context, session string, after, through int64) (records []compact.Record, cursor int64, err error) {
	if err := s.checkSession(session); err != nil {
		return nil, 0, err
	}
	const query = `SELECT t.sequence,t.kind,m.body,m.refs,e.memory_role,
 CASE WHEN e.memory_bytes>=? THEN '' ELSE e.memory_text END,
 COALESCE(m.content_bytes,e.memory_bytes,0),COALESCE(e.memory_source,0),t.source_sequence,
 CASE WHEN ` + outputScope + ` THEN coalesce(json_extract(e.display_args,'$.path'),'') END,
 json_extract(e.refs,'$."[\"output\"]"')
 FROM timeline t
 LEFT JOIN messages m ON t.kind='message' AND m.sequence=t.source_sequence
 LEFT JOIN tool_events e ON t.kind='event' AND e.sequence=t.source_sequence
 WHERE t.sequence>? AND t.sequence<=? AND NOT (` + transientObservationSQL + `)
 ORDER BY t.sequence LIMIT 64`
	rows, err := s.db.QueryContext(ctx, query, largeObservationBytes, after, through)
	if err != nil {
		return nil, after, err
	}
	type entry struct {
		record     storedRecord
		role, text string
		outputPath *string
		public     int64
		source     int64
		textBytes  int
	}
	var page []entry
	// Within this page advertise only the newest reference to an identical
	// stored result for the same path. Never merge the operations themselves.
	type identity struct{ payload, path string }
	var latest map[identity]int
	bytes := 0
	cursor = after
	for rows.Next() {
		var e entry
		var role, text, payload *string
		var contentBytes int
		if err = rows.Scan(&e.record.sequence, &e.record.kind, &e.record.body, &e.record.refs, &role, &text, &contentBytes, &e.public, &e.source, &e.outputPath, &payload); err != nil {
			break
		}
		if role != nil {
			e.role = *role
		}
		if text != nil {
			e.text = *text
		}
		if contentBytes < 0 || contentBytes > content.MaxBytes {
			err = faults.New(diagcatalog.IntegrityFailed, diagcatalog.ContentStoredPayloadIntegrityCheckFailed)
			break
		}
		e.textBytes = contentBytes

		if bytes+contentBytes > 16*1024*1024 && cursor > after {
			break
		}
		if payload != nil && e.outputPath != nil && e.public == 0 && e.role == "outcome" {
			if latest == nil {
				latest = make(map[identity]int)
			}
			key := identity{*payload, *e.outputPath}
			if prev, ok := latest[key]; ok {
				page[prev].outputPath = nil
			}
			latest[key] = len(page)
		}
		bytes += contentBytes
		page = append(page, e)
		cursor = e.record.sequence
	}
	err = errors.Join(err, rows.Err(), rows.Close())
	if err != nil {
		return nil, cursor, err
	}
	if len(page) == 0 {
		return nil, max(after, through), nil
	}
	lease := processmemory.NewPayloadLease()
	defer lease.Close()
	if bytes >= largeObservationBytes {
		if err := lease.Resize(bytes*4 + 1<<20); err != nil {
			return nil, cursor, err
		}
	}
	for i := range page {
		e := &page[i]
		if e.record.kind != "event" || e.public > 0 || e.role == "" || e.textBytes < largeObservationBytes {
			continue
		}
		if err := s.db.QueryRowContext(ctx, "SELECT memory_text FROM tool_events WHERE sequence=?", e.source).Scan(&e.text); err != nil {
			return nil, cursor, err
		}
		if len(e.text) != e.textBytes {
			return nil, cursor, faults.New(diagcatalog.IntegrityFailed, diagcatalog.ContentStoredPayloadIntegrityCheckFailed)
		}
	}
	var shared map[string]string
	if s.room != nil {
		messages := make([]storedRecord, 0, len(page))
		for _, e := range page {
			if e.record.kind == "message" {
				messages = append(messages, e.record)
			}
		}
		shared, err = s.sharedContext(ctx, messages)
		if err != nil {
			return nil, cursor, err
		}
	}
	fields := map[string]bool{"source": true, "id": true, "role": true, "tool_name": true, "content": true, "incomplete": true}
	var sequences []any
	for _, e := range page {
		if e.public > 0 {
			sequences = append(sequences, e.public)
		}
	}
	var authored map[int64]string
	if len(sequences) > 0 {
		authored, err = s.publicContexts(ctx, sequences)
		if err != nil {
			return nil, cursor, err
		}
	}
	for _, e := range page {
		if e.record.kind == "message" {
			message, _, err := s.contextRecord(ctx, e.record, fields, shared)
			if err != nil {
				return nil, cursor, err
			}
			projected, err := history.Compaction([]history.Record{{Sequence: e.record.sequence, Kind: "message", Message: message}})
			if err != nil {
				return nil, cursor, err
			}
			records = append(records, projected...)
		} else if e.public > 0 {
			text, ok := authored[e.public]
			if !ok {
				return nil, cursor, faults.Errorf(diagcatalog.SqliteAuthoredPublicNoteIsMissing, e.public)
			}
			records = append(records, compact.Record{Sequence: e.record.sequence, Role: "peer", Text: text})
		} else if e.role != "" && e.text != "" {
			if e.outputPath != nil {
				e.text += "\nSaved output: " + tool.HistoryCall(e.source)
				if *e.outputPath != "" {
					e.text += " " + *e.outputPath
				}
			}
			records = append(records, compact.Record{Sequence: e.record.sequence, Role: e.role, Text: e.text})
		}
	}
	return records, cursor, nil
}
