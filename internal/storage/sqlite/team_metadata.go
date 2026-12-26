// Purpose: Resolve public routing metadata and thread membership without loading referenced bodies.
// Pattern: Narrow SQLite projection.
// Usage: Reply validation and compaction references query the owning public session.
// Related: internal/agent/channel/message.go, internal/storage/sqlite/team_messages.go.
package sqlite

import (
	"context"
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/record"
)

// Public reads, thread edges and forwards must resolve the same audience.
const teamPublicRows = `
 FROM timeline t
 LEFT JOIN messages m ON t.kind='message' AND m.sequence=t.source_sequence
 LEFT JOIN tool_events e ON t.kind='event' AND e.sequence=t.source_sequence
 WHERE (m.role='user' OR e.kind IN
 ('team_message','team_progress','team_work','team_discussion','team_observation','team_status'))`

func (s *Store) TeamMessageMetadata(ctx context.Context, sequence int64) (channel.Metadata, error) {
	const query = `SELECT CASE WHEN t.kind='message' THEN 'user' ELSE json_extract(e.body,'$.agent') END,
 CASE WHEN t.kind='message' THEN 'user_message' ELSE e.kind END, COALESCE(m.raw_bytes,e.raw_bytes),
 COALESCE(json_extract(e.body,'$.team.forward'),0)` + teamPublicRows + ` AND t.sequence=?`
	value := channel.Metadata{Sequence: sequence}
	err := s.db.QueryRowContext(ctx, query, sequence).Scan(&value.From, &value.Kind, &value.Bytes, &value.Forward)
	return value, err
}

// Ascend via timeline keys, then retain only reply edges newer than the
// root. Every link must point backwards, so malformed cycles terminate.
// INTEGER affinity lets SQLite index the parent join once for this query.
// Forwarded messages start their own conversations unless they also reply.
const teamThread = `WITH RECURSIVE
 room(id,parent) AS NOT MATERIALIZED (
   SELECT t.sequence,json_extract(e.body,'$.team.reply_to')` + teamPublicRows + ` AND t.sequence<=?
 ), ancestors(id,parent) AS (
   SELECT id,parent FROM room WHERE id=?
   UNION ALL
   SELECT r.id,r.parent FROM ancestors a JOIN room r ON r.id=a.parent AND r.id<a.id
 ), root(id) AS (
   SELECT id FROM ancestors WHERE COALESCE(parent,0)=0
 ), edges(id,parent) AS MATERIALIZED (
   SELECT id,CAST(parent AS INTEGER) FROM room
   WHERE id>(SELECT id FROM root) AND parent>=(SELECT id FROM root) AND parent<id
 ), thread(id) AS (
   SELECT id FROM root
   UNION ALL
   SELECT e.id FROM thread t JOIN edges e ON e.parent=t.id
 ), `

// teamIndex reads routing fields from the envelope, including for a large
// attachment or post. It never opens content blocks or private records.
func (s *Store) teamIndex(ctx context.Context, after, through int64, limit int) ([]channel.Message, error) {
	const query = `SELECT t.sequence,
 CASE WHEN t.kind='message' THEN 'user' ELSE json_extract(e.body,'$.agent') END,
 COALESCE(json_extract(e.body,'$.team.reply_to'),0),COALESCE(json_extract(e.body,'$.team.forward'),0),
 COALESCE(json_extract(e.body,'$.team.forward_author'),''),COALESCE(json_extract(e.body,'$.team.mentions'),'')
 ` + teamPublicRows + ` AND t.sequence>? AND t.sequence<=? ORDER BY t.sequence LIMIT ?`
	rows, err := s.db.QueryContext(ctx, query, after, through, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []channel.Message
	for rows.Next() {
		var message channel.Message
		var note record.TeamNote
		var mentions string
		if err := rows.Scan(&message.Sequence, &message.From, &note.ReplyTo, &note.Forward, &note.ForwardAuthor, &mentions); err != nil {
			return nil, err
		}
		if mentions != "" {
			if err := json.Unmarshal([]byte(mentions), &note.Mentions); err != nil {
				return nil, err
			}
		}
		if note.ReplyTo > 0 || note.Forward > 0 || len(note.Mentions) > 0 {
			message.Note = &note
		}
		out = append(out, message)
	}
	return out, rows.Err()
}
