// Purpose: Resolve received public bodies in batches without copying them through full-message JSON.
// Pattern: Page-scoped authenticated content projection.
// Usage: ContextMessages and MemoryRecords load bounded metadata before restoring shared content.
// Related: internal/storage/sqlite/team_payloads.go, internal/storage/sqlite/context.go.
package sqlite

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	teamchannel "github.com/keonho-kim/meca/internal/agent/team/channel"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	recordcontent "github.com/keonho-kim/meca/internal/storage/content"
)

func placeholders(count int) string { return strings.TrimSuffix(strings.Repeat("?,", count), ",") }

func (s *Store) sharedContext(ctx context.Context, page []storedRecord) (map[string]string, error) {
	if s.room == nil {
		return nil, nil
	}
	ids := map[string]bool{}
	args := make([]any, 0, len(page))
	for _, r := range page {
		var refs map[string]string
		if err := json.Unmarshal(r.refs, &refs); err != nil {
			return nil, err
		}
		if id, quoted := recordcontent.Reference(refs[`["content"]`]); id != "" && !quoted && !ids[id] {
			ids[id] = true
			args = append(args, id)
		}
	}
	if len(args) == 0 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,raw_bytes,body,digest FROM payloads WHERE codec=3 AND id IN ("+placeholders(len(args))+")", args...)
	if err != nil {
		return nil, err
	}
	type ref struct {
		id       string
		sequence int64
		size     int
		digest   string
	}
	var refs []ref
	args = nil
	for rows.Next() {
		var id string
		var size int
		var body, digest []byte
		var value roomPayload
		if err = rows.Scan(&id, &size, &body, &digest); err != nil {
			break
		}
		if err = json.Unmarshal(body, &value); err != nil || value.Sequence < 1 {
			err = faults.Errorf(diagcatalog.SqliteInvalidPublicConversationReference)
			break
		}
		refs = append(refs, ref{id: id, sequence: value.Sequence, size: size, digest: hex.EncodeToString(digest)})
		args = append(args, value.Sequence)
	}
	err = errors.Join(err, rows.Err(), rows.Close())
	if err != nil {
		return nil, err
	}
	if len(refs) == 0 {
		return nil, nil
	}
	bySequence, err := s.publicContexts(ctx, args)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(refs))
	for _, ref := range refs {
		content, ok := bySequence[ref.sequence]
		encoded, err := s.room.teamContent.encoding(ref.sequence, content)
		if err != nil {
			return nil, err
		}
		if !ok || encoded.size != ref.size || encoded.id != ref.digest {
			return nil, faults.Errorf(diagcatalog.SqliteReferencedPublicMessageFailedLengthHashVerification)
		}
		out[ref.id] = content
	}
	return out, nil
}
func (s *Store) publicMessage(ctx context.Context, record storedRecord, prefix *string) (teamchannel.Message, error) {
	message := teamchannel.Message{Sequence: record.sequence, Session: s.session.ID, Prefix: prefix}
	if record.kind == "message" {
		value, _, err := s.contextRecord(ctx, record, nil, nil)
		if err != nil {
			return message, err
		}
		if value.Role != "user" {
			return message, faults.Errorf(diagcatalog.SqlitePublicSourceIsNotAUserInstruction)
		}
		message.From, message.Text = "user", value.Content
		message.Images = value.Images
	} else {
		if prefix == nil {
			return message, faults.Errorf(diagcatalog.SqlitePublicContextPrefixIsMissing)
		}
		value, err := s.publicEvent(ctx, record)
		if err != nil {
			return message, err
		}
		if value.Kind != "team_message" && value.Kind != "team_progress" && value.Kind != "team_work" && value.Kind != "team_discussion" && value.Kind != "team_observation" && value.Kind != "team_status" {
			return message, faults.Errorf(diagcatalog.SqliteSourceIsNotPublicConversation)
		}
		if err := value.Team.Check(value.Kind); err != nil {
			return message, err
		}
		message.From, message.Text, message.Final = value.Agent, value.Text, value.Final
		message.Note = value.Team
		message.Discussion = value.Kind == "team_discussion"
		message.FromStream = value.Kind == "team_progress"
		message.Declaration = value.Kind == "team_work"
		message.Passive = value.Kind == "team_status"
		message.Observation = value.Kind == "team_observation" || message.Passive
	}
	return message, nil
}

// Public messages normally have only a text reference. Keep notes and
// attribution in the envelope and stream the separately stored field once.
func (s *Store) publicEvent(ctx context.Context, r storedRecord) (runrecord.Event, error) {
	var event runrecord.Event
	if len(r.refs) > 2 {
		var refs map[string]string
		if err := json.Unmarshal(r.refs, &refs); err != nil {
			return event, err
		}
		if ref := refs[`["text"]`]; len(refs) == 1 && ref != "" {
			var envelope struct {
				runrecord.Event
				Text json.RawMessage `json:"text"`
			}
			if err := json.Unmarshal(r.body, &envelope); err != nil {
				return event, err
			}
			if string(envelope.Text) != "null" {
				return event, faults.Errorf(diagcatalog.ContentInvalidStoredPayloadPlaceholder)
			}
			event = envelope.Event
			text, err := s.loadContextText(ctx, ref)
			event.Text = text
			return event, err
		}
	}
	body, err := s.unpackRecord(ctx, r, nil)
	if err != nil {
		return event, err
	}
	err = json.Unmarshal(body, &event)
	return event, err
}
