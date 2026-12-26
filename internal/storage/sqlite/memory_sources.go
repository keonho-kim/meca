// Purpose: Read selected message content and stored observations for history projections.
// Pattern: SQLite projection adapter.
// Usage: Compaction and saved-memory retrieval choose their own message projection.
// Related: internal/storage/sqlite/events.go, internal/storage/sqlite/record_codec.go.
package sqlite

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/keonho-kim/meca/internal/agent/compact"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/content"
	"github.com/keonho-kim/meca/internal/storage/history"
)

// Keep a private reference to a computed result, never the value itself.
const selectedResult = `(e.kind='tool_succeeded' AND json_extract(e.body,'$.call.name')='codemode' AND (
 json_type(e.body,'$.output.console') IS NOT NULL OR
 (json_extract(e.body,'$.code_stats.return_status')='value' AND
 (json_type(e.body,'$.output.result')<>'null' OR json_extract(e.refs,'$."[\"output\"]"') IS NOT NULL))))`

func (s *Store) MemoryRecords(ctx context.Context, session string, after, through int64) (records []compact.Record, cursor int64, err error) {
	if err := s.checkSession(session); err != nil {
		return nil, 0, err
	}
	// Legacy memory_text can contain complete commands and logs. Select only
	// typed facts for both old and new journals, before payload hydration.
	const query = `SELECT t.sequence,t.kind,
 json_remove(m.body,'$.calls','$.images','$.reasoning','$.reasoning_state'),m.refs,
 coalesce(m.content_bytes,CASE WHEN e.memory_source>0 THEN e.memory_bytes ELSE 0 END),
 coalesce(e.memory_source,0),
 coalesce(nullif(json_extract(e.body,'$.operation.Name'),''),json_extract(e.body,'$.call.name'),''),
 coalesce(nullif(json_extract(e.body,'$.operation.Status'),''),json_extract(e.body,'$.checkpoint.status'),e.kind,''),
 coalesce(json_extract(e.body,'$.error_code'),json_extract(e.body,'$.operation.Failure.code'),''),
 coalesce(json_extract(e.body,'$.operation.Process.Status'),''),
 coalesce(json_extract(e.body,'$.operation.Process.CommandID'),''),
 coalesce(json_extract(e.body,'$.operation.Process.ExitCode'),0),
 json_extract(e.body,'$.operation.Changes'),
 CASE WHEN (` + readableHistory + ` OR (e.kind='tool_succeeded' AND json_extract(e.body,'$.call.name')='codemode'))
 AND coalesce(json_array_length(e.body,'$.operation.Changes'),0)=0 THEN e.sequence ELSE 0 END,
 coalesce(json_extract(e.display_args,'$.path'),''),
 json_extract(e.refs,'$."[\"output\"]"')
 FROM timeline t
 LEFT JOIN messages m ON t.kind='message' AND m.sequence=t.source_sequence
 LEFT JOIN tool_events e ON t.kind='event' AND e.sequence=t.source_sequence
 WHERE t.sequence>? AND t.sequence<=? AND (
 (e.memory_source>0 AND json_extract(e.body,'$.source.kind') IN ('team_message','team_discussion')) OR
 (e.memory_source=0 AND (
   (e.kind='tool_succeeded' AND (json_type(e.body,'$.operation')='object' OR ` + selectedResult + `))
   OR e.kind IN ('command_finished','tool_failed')
   OR (e.kind='tool_interrupted' AND (json_type(e.body,'$.code_stats') IS NULL OR json_extract(e.body,'$.error_code') IS NOT NULL))
   OR (e.kind='run_checkpoint' AND json_extract(e.body,'$.checkpoint.status') IN ('stopped','interrupted')))) OR
 (m.content_bytes>0 AND (m.role IN ('user','assistant')
 OR (m.role='system' AND json_extract(m.body,'$.source.kind') IN ('team_message','team_discussion')))))
 ORDER BY t.sequence LIMIT 64`
	rows, err := s.db.QueryContext(ctx, query, after, through)
	if err != nil {
		return nil, after, err
	}
	type entry struct {
		record storedRecord
		fact   history.ExecutionFact
		public int64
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
		var payload *string
		var changes []byte
		var contentBytes int
		fact := &e.fact
		if err = rows.Scan(&e.record.sequence, &e.record.kind, &e.record.body, &e.record.refs, &contentBytes, &e.public,
			&fact.Name, &fact.Status, &fact.Code, &fact.Process, &fact.CommandID, &fact.ExitCode,
			&changes, &fact.Reference, &fact.Path, &payload); err != nil {
			break
		}
		if len(changes) != 0 {
			if err = json.Unmarshal(changes, &fact.Changes); err != nil {
				break
			}
		}
		if contentBytes < 0 || contentBytes > content.MaxBytes {
			err = faults.New(diagcatalog.IntegrityFailed, diagcatalog.ContentStoredPayloadIntegrityCheckFailed)
			break
		}
		if bytes+contentBytes > 16*1024*1024 && cursor > after {
			break
		}
		if payload != nil && fact.Reference > 0 && fact.Path != "" && fact.Status == "tool_succeeded" {
			if latest == nil {
				latest = make(map[identity]int)
			}
			key := identity{*payload, fact.Path}
			if prev, ok := latest[key]; ok {
				page[prev].fact.Reference = 0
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
	fields := map[string]bool{"source": true, "role": true, "content": true, "incomplete": true}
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
			if speech := history.Speech(e.record.sequence, message); speech.Text != "" {
				records = append(records, speech)
			}
		} else if e.public > 0 {
			text, ok := authored[e.public]
			if !ok {
				return nil, cursor, faults.Errorf(diagcatalog.SqliteAuthoredPublicNoteIsMissing, e.public)
			}
			records = append(records, compact.Record{Sequence: e.record.sequence, Role: "peer", Text: text})
		} else if fact := e.fact.Record(e.record.sequence); fact.Text != "" {
			records = append(records, fact)
		}
	}
	return records, cursor, nil
}
