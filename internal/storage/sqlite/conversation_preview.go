// Purpose: Add a bounded last-user preview to terminal conversation snapshots.
// Pattern: Read-only projection over the reader's single attached session.
// Usage: Terminal startup and opt-in WebUI pages reuse the same preview without changing titles.
// Related: internal/storage/sqlite/conversation_reader.go, internal/storage/sqlite/text_prefix.go.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/content"
	"github.com/keonho-kim/meca/internal/storage/session"
)

const requestPreviewBytes = 320

// Previews are optional. A damaged message must not hide a usable conversation.
// Never copy image payloads or hydrate long requests in full just to show the picker.
func (r *conversationReader) previewRequest(ctx context.Context, c *session.Conversation) bool {
	var body, refs []byte
	err := r.db.QueryRowContext(ctx, `SELECT body,refs FROM candidate.messages
	WHERE sequence=(SELECT sequence FROM candidate.messages WHERE role='user' ORDER BY sequence DESC LIMIT 1)
	AND length(body)+length(refs)<=?`, 4*content.Threshold).Scan(&body, &refs)
	if err != nil {
		return err == sql.ErrNoRows
	}
	var m struct {
		content.MessageText
		Images []json.RawMessage `json:"images"`
	}
	if json.Unmarshal(body, &m) != nil {
		return false
	}
	text, clipped, err := m.Prefix(refs, func(id string, n int) (string, bool, error) {
		memory := processmemory.NewPayloadLease()
		defer memory.Close()
		store := Store{db: r.db}
		defer store.codec.Close()
		return store.readTextPrefix(ctx, id, newReadBudget(content.Threshold, memory.Resize), n)
	}, requestPreviewBytes)
	if err != nil {
		return false
	}
	c.RequestImage = len(m.Images) > 0
	text = strings.Join(strings.Fields(text), " ")
	c.LastRequest = conversationSummary(text)
	c.RequestClipped = clipped || len(c.LastRequest) < len(text)
	return true
}

// ProjectSessionList binds the workspace once. Resolve request text only for
// the final page, after sorting and filtering the metadata-only snapshot.
func (s *Sessions) ProjectSessionList(project string) func(context.Context, string, int, bool) ([]session.Conversation, string, error) {
	return func(ctx context.Context, cursor string, limit int, includeRequest bool) ([]session.Conversation, string, error) {
		items, next, err := s.ConversationPage(ctx, project, cursor, limit)
		if err == nil && includeRequest && len(items) > 0 {
			err = s.previewPage(ctx, project, items)
		}
		return items, next, err
	}
}

func (s *Sessions) previewPage(ctx context.Context, project string, items []session.Conversation) (err error) {
	directory, _, err := s.projectDirectory(project, false)
	if err != nil {
		return err
	}
	reader, err := openConversationReader(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, reader.Close()) }()
	for i := range items {
		row := &items[i]
		if row.Unavailable != "" {
			continue
		}
		file := conversationFile{path: filepath.Join(directory, row.ID+".db"), id: row.ID, group: filepath.Base(directory), preview: true}
		current, err := readCatalogTitle(ctx, reader, file)
		if err != nil {
			return err
		}
		if c := current.conversation; c.Session == row.Session && c.Updated == row.Updated {
			row.LastRequest, row.RequestImage, row.RequestClipped = c.LastRequest, c.RequestImage, c.RequestClipped
		}
	}
	return ctx.Err()
}
