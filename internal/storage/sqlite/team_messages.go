// Purpose: Store public messages once and read complete room messages in committed timeline order.
// Pattern: Room log adapter over the existing conversation journal.
// Usage: Team serializes public appends separately; private sessions receive committed sequence cursors.
// Related: internal/storage/sqlite/team_members.go, internal/agent/team/types.go.
package sqlite

import (
	"context"
	"strconv"

	"github.com/keonho-kim/meca/internal/agent/board"
	teamidentity "github.com/keonho-kim/meca/internal/agent/identity"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	teamchannel "github.com/keonho-kim/meca/internal/agent/team/channel"
	"github.com/keonho-kim/meca/internal/agent/work"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *Store) AppendTeamMessage(ctx context.Context, message teamchannel.Message) (teamchannel.Message, error) {
	if message.Text == "" && len(message.Images) == 0 || message.From != "user" && (len(message.Text) > 64*1024*1024 || len(message.Images) > 0) {
		return message, faults.Errorf(diagcatalog.SqliteInvalidPublicMessage)
	}
	if message.Passive && !message.Observation || message.Observation && (message.From == "user" || message.FromStream || message.Declaration || message.Discussion || message.Final) || message.Declaration && (message.From == "user" || message.FromStream || message.Discussion || message.Final) || message.Discussion && (message.From == "user" || message.FromStream || message.Final) || message.From == "user" && message.Note != nil {
		return message, faults.Errorf(diagcatalog.SqliteInconsistentPublicMessageProvenance)
	}
	message.MessageRef = runrecord.MessageReference{}
	message.Note = message.Note.Clone()
	var records []runrecord.Entry
	if message.From == "user" {
		records = []runrecord.Entry{{Message: &modelapi.Message{Presentation: message.Presentation, ID: "team-user", Role: "user", Content: message.Text, Images: message.Images}}}
	} else {
		if !teamidentity.ValidName(message.From) {
			return message, faults.Errorf(diagcatalog.SqliteInvalidPublicSender)
		}
		event := runrecord.Event{Presentation: message.Presentation, Kind: message.Kind(), Agent: message.From, Final: message.Final, Text: message.Text, Team: message.Note}
		records = []runrecord.Entry{{Event: &event}}
		if message.Final {
			records = append([]runrecord.Entry{{MessageReceipt: &message.MessageRef, Message: &modelapi.Message{Presentation: message.Presentation, ID: "team-report", Role: "assistant", Content: message.Text}}}, records...)
		}
	}
	if message.Reference != nil {
		if !message.Observation {
			return message, faults.Errorf(diagcatalog.SqliteOnlyExecutionObservationsCanAttachAnOriginal)
		}
		reference := runrecord.Event{Kind: "team_reference", Agent: message.From, Reference: message.Reference}
		records = append([]runrecord.Entry{{Event: &reference}}, records...)
	}
	receipt := journalReceipt{public: &message}
	if err := s.commit(ctx, s.session.ID, records, 0, &receipt); err != nil {
		return message, err
	}
	message.Sequence = receipt.timeline
	if message.Discussion || message.Final && message.From != "user" {
		root := s
		a := board.Actor{Task: message.Task, Name: message.From, Session: s.session.ID, Space: work.Team.String()}
		if s.boardRoot != nil {
			root = s.boardRoot
			a.Branch = a.Session
			a.Space = work.Swarm.String()
		}
		p := board.Post{Actor: a, Tool: "discussion", Title: board.Title(message.Text), Source: receipt.timeline, Key: a.Session + "/team/" + strconv.FormatInt(receipt.timeline, 10)}
		if message.Final {
			p.Tool = "report"
		}
		if message.Note != nil && message.Note.ReplyTo > 0 {
			var parent int64
			key := a.Session + "/team/" + strconv.FormatInt(message.Note.ReplyTo, 10)
			if err := root.db.QueryRowContext(ctx, "SELECT coalesce((SELECT sequence FROM board_posts WHERE event_key=?),0)", key).Scan(&parent); err != nil {
				return message, err
			}
			p.Parent = parent
		}
		if _, err := root.PublishPost(ctx, p); err != nil {
			return message, err
		}
	}
	return message, nil
}

func (s *Store) TeamMessages(ctx context.Context, after, through int64, budget teamchannel.PageBudget) ([]teamchannel.Message, error) {
	if through == 0 {
		through = 1 << 62
	}
	if after < 0 || through < after || budget.Entries < 1 || budget.Entries > 200 || budget.Bytes < 0 || budget.Bytes > teamchannel.PageBytes {
		return nil, faults.Errorf(diagcatalog.SqliteInvalidRoomPage)
	}
	// Select by declared size before projecting record bodies or frozen prefixes.
	const query = `WITH candidates AS (
 SELECT t.sequence, t.kind, t.source_sequence, COALESCE(m.raw_bytes, e.raw_bytes) AS size
 FROM timeline t
 LEFT JOIN messages m ON t.kind='message' AND m.sequence=t.source_sequence
 LEFT JOIN tool_events e ON t.kind='event' AND e.sequence=t.source_sequence
 WHERE t.sequence>? AND t.sequence<=? AND (m.role='user' OR e.kind IN
 ('team_message','team_progress','team_work','team_discussion','team_observation','team_status'))
 ORDER BY t.sequence LIMIT ?
), budgeted AS (
 SELECT *, SUM(size) OVER (ORDER BY sequence) AS used, ROW_NUMBER() OVER (ORDER BY sequence) AS ordinal
 FROM candidates
)
SELECT p.sequence, p.kind, COALESCE(m.body,e.body), COALESCE(m.refs,e.refs), p.size
FROM budgeted p
LEFT JOIN messages m ON p.kind='message' AND m.sequence=p.source_sequence
LEFT JOIN tool_events e ON p.kind='event' AND e.sequence=p.source_sequence
WHERE p.used<=? OR (? AND p.ordinal=1)
ORDER BY p.sequence`
	page, err := s.recordPage(ctx, query, after, through, budget.Entries, budget.Bytes, budget.AllowOversizedFirst)
	if err != nil {
		return nil, err
	}
	prefixes, err := s.publicPrefixes(ctx, page)
	if err != nil {
		return nil, err
	}
	out := make([]teamchannel.Message, 0, len(page))
	size := 0
	for _, record := range page {
		if !budget.Fits(len(out), size, record.size) {
			break
		}
		message, err := s.publicMessage(ctx, record, prefixes[record.sequence])
		if err != nil {
			return nil, err
		}

		cost := max(record.size, message.ContextBytes())
		if !budget.Fits(len(out), size, cost) {
			break
		}
		size += cost
		out = append(out, message)
	}
	return out, nil
}
