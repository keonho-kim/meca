// Purpose: Project consumed tool pages before loading original observations from SQLite.
// Pattern: Repository read projection with a durable assistant acknowledgement.
// Usage: Decision history, compaction tail selection and summary sources share the classification.
// Related: internal/storage/sqlite/context.go, internal/storage/sqlite/memory_sources.go.
package sqlite

import (
	"context"
	"database/sql"
	"errors"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

const decisionPageSize = 64
const largeObservationBytes = 1 << 20

const transientObservationSQL = `CASE WHEN m.role='tool' AND json_extract(m.body,'$.transient_observation')=1 THEN 1 ELSE 0 END`

func (s *Store) lastCompletedDecision(ctx context.Context, through int64) (int64, error) {
	var sequence int64
	err := s.db.QueryRowContext(ctx, `
 SELECT t.sequence FROM timeline t JOIN messages m ON m.sequence=t.source_sequence
 WHERE t.kind='message' AND t.sequence<=? AND (
 (m.role='assistant' AND COALESCE(json_extract(m.body,'$.incomplete'),0)=0
 AND COALESCE(json_extract(m.body,'$.preserve_observations'),0)=0)
 OR (m.role='tool' AND json_extract(m.body,'$.acknowledges_input')=1))
 ORDER BY t.sequence DESC LIMIT 1`, through).Scan(&sequence)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return sequence, err
}

func (s *Store) decisionPage(ctx context.Context, completed, bound int64, tail bool) ([]storedRecord, error) {
	const selectRecords = `SELECT t.sequence,t.kind,
 CASE WHEN t.sequence<? AND (` + transientObservationSQL + `) THEN
   json_object('role','tool','id',json_extract(m.body,'$.id'),
     'tool_call_id',json_extract(m.body,'$.tool_call_id'),'tool_name',json_extract(m.body,'$.tool_name'),'content',coalesce(json_extract(m.body,'$.observation_receipt'),?))
 ELSE m.body END,
 m.refs,m.raw_bytes,` + transientObservationSQL + `,`
	const resultSequence = `CASE WHEN m.role='tool' AND json_extract(m.body,'$.tool_name')='codemode' THEN coalesce((
 SELECT e.sequence FROM timeline n JOIN tool_events e ON n.kind='event' AND e.sequence=n.source_sequence
 WHERE n.sequence=t.sequence+1 AND e.kind='tool_succeeded' AND json_extract(e.body,'$.call.name')='codemode'
 AND json_extract(e.body,'$.call.id')=json_extract(m.body,'$.tool_call_id') AND json_type(e.body,'$.output') IS NOT NULL),0) ELSE 0 END`
	const source = ` FROM timeline t JOIN messages m ON t.kind='message' AND m.sequence=t.source_sequence`
	query := selectRecords + resultSequence + source + " WHERE t.sequence>? ORDER BY t.sequence LIMIT ?"
	if tail {
		// Tail selection needs pair metadata only, never the event payload.
		query = selectRecords + "0" + source + " WHERE t.sequence<? ORDER BY t.sequence DESC LIMIT ?"
	}
	page, err := s.readRecordPage(ctx, true, nil, query, completed, toolapi.ObservationRead, bound, decisionPageSize)
	for i := range page {
		record := &page[i]
		if record.transientObservation && record.sequence < completed {
			record.transientObservation = false
			record.refs = []byte("{}")
			record.size = len(record.body)
		}
	}
	return page, err
}
