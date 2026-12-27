// Purpose: Add a bounded last-user preview to terminal conversation snapshots.
// Pattern: Read-only projection over the reader's single attached session.
// Usage: Only terminal startup scans request this field; shared session titles remain independent.
// Related: internal/storage/sqlite/conversation_reader.go, internal/storage/sqlite/text_prefix.go.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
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
	text, _, err := m.Prefix(refs, func(id string, n int) (string, bool, error) {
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
	c.LastRequest = conversationSummary(strings.Join(strings.Fields(text), " "))
	return true
}
