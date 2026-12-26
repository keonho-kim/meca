// Purpose: Store public messages once and read notices or originals in committed timeline order.
// Pattern: Room log adapter over the existing conversation journal.
// Usage: Team serializes public appends separately; private sessions receive committed sequence cursors.
// Related: internal/storage/sqlite/team_members.go, internal/agent/team/types.go.
package sqlite

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/board"
	teamchannel "github.com/keonho-kim/meca/internal/agent/channel"
	teamidentity "github.com/keonho-kim/meca/internal/agent/identity"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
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
	if message.Final && s.boardRoot != nil && records[0].MessageReceipt != nil {
		records[0].Board = &board.Post{Actor: board.Actor{Space: work.Swarm.String(), Task: message.Task, Session: s.session.ID, Branch: s.session.ID, Name: message.From},
			Title: board.Title(message.Text), Tool: "report", Key: s.session.ID + "/report/" + message.Presentation}
	}
	receipt := journalReceipt{public: &message}
	if err := s.commit(ctx, s.session.ID, records, 0, &receipt); err != nil {
		return message, err
	}
	if err := s.publishEvidence(ctx, records); err != nil {
		return message, err
	}
	message.Sequence = receipt.timeline
	return message, nil
}

func (s *Store) TeamMessages(ctx context.Context, after, through int64, budget teamchannel.PageBudget) ([]teamchannel.Message, error) {
	if through == 0 {
		through = 1 << 62
	}
	if after < 0 || through < after || budget.Thread < 0 || budget.Entries < 1 || budget.Entries > 200 || budget.Bytes < 0 || budget.Bytes > teamchannel.PageBytes {
		return nil, faults.Errorf(diagcatalog.SqliteInvalidRoomPage)
	}
	if budget.Index {
		return s.teamIndex(ctx, after, through, budget.Entries)
	}
	// Routing metadata lives in the event envelope. Budget the notice alone
	// and omit text references before any payload can be hydrated.
	const candidates = `candidates AS (
 SELECT t.sequence, t.kind, t.source_sequence, COALESCE(m.raw_bytes, e.raw_bytes) AS original_size,
 CASE WHEN ? AND e.kind='team_discussion' THEN json_remove(e.body,'$.text') END AS notice` + teamPublicRows + ` AND t.sequence>? AND t.sequence<=?`
	const pageQuery = ` ORDER BY t.sequence LIMIT ?
), projected AS (
 SELECT *,COALESCE(length(CAST(notice AS BLOB)),original_size) AS size FROM candidates
), budgeted AS (
 SELECT *, SUM(size) OVER (ORDER BY sequence) AS used, ROW_NUMBER() OVER (ORDER BY sequence) AS ordinal
 FROM projected
)
SELECT p.sequence, p.kind, COALESCE(p.notice,m.body,e.body),
 CASE WHEN p.notice IS NOT NULL THEN '{}' ELSE COALESCE(m.refs,e.refs) END, p.size`
	const bodies = `
FROM budgeted p
LEFT JOIN messages m ON p.kind='message' AND m.sequence=p.source_sequence
LEFT JOIN tool_events e ON p.kind='event' AND e.sequence=p.source_sequence
WHERE p.used<=? OR (? AND p.ordinal=1)
ORDER BY p.sequence`
	var page []storedRecord
	var threadEnd int64
	var err error
	if budget.Thread > 0 {
		const query = teamThread + candidates + ` AND t.sequence IN (SELECT id FROM thread)` + pageQuery + `, (SELECT MAX(id) FROM thread)` + bodies
		page, err = s.readRecordPage(ctx, false, &threadEnd, query, through, budget.Thread, budget.Notices, after, through, budget.Entries, budget.Bytes, budget.AllowOversizedFirst)
	} else {
		page, err = s.recordPage(ctx, "WITH "+candidates+pageQuery+bodies, budget.Notices, after, through, budget.Entries, budget.Bytes, budget.AllowOversizedFirst)
	}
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
	if len(out) > 0 && out[len(out)-1].Sequence < threadEnd {
		out[len(out)-1].MoreReplies = true
	}
	return out, nil
}
