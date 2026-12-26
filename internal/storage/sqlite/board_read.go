// Purpose: Reopen only the original selected by a permitted board row.
// Pattern: Bounded, transient read leases over existing session journals.
// Usage: Every read rechecks visibility and reuses the requesting agent's mask.
// Related: internal/storage/sqlite/tool_history.go, internal/storage/sqlite/board.go.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/content"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func (s *Store) ReadPost(ctx context.Context, a board.Actor, id int64, out tool.HistoryOutput, mask func() func(string, bool) string) (err error) {
	var origin, branch, body, kind string
	var source int64
	err = s.db.QueryRowContext(ctx, `SELECT origin,branch,source,body,tool FROM board_posts WHERE sequence=? AND `+boardAccess, id, a.Space, a.Session, a.Session, a.Session, a.Branch, a.Branch, a.Branch, a.Session).Scan(&origin, &branch, &source, &body, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return history.ErrNotFound
	}
	if err != nil {
		return err
	}
	if source == 0 {
		out.ResetText()
		_, err = io.WriteString(out, mask()(body, true))
		return err
	}
	owner := s
	for _, key := range []string{branch, origin} {
		if key == "" || key == owner.session.ID || origin == owner.session.ID {
			continue
		}
		catalog, e := owner.teamSessions()
		if e != nil {
			return e
		}
		child, e := catalog.OpenRead(ctx, owner.session.ProjectRoot, key)
		if e != nil {
			return e
		}
		defer func() { err = errors.Join(err, child.Close()) }()
		owner = child
	}
	if owner.session.ID != origin {
		return history.ErrNotFound
	}
	if kind == "report" || kind == "discussion" {
		lease := processmemory.NewPayloadLease()
		defer lease.Close()
		request := history.OriginalSource{HistorySequence: source, Field: history.OriginalText}
		text, ok, err := owner.OpenOriginal(ctx, request, lease.Resize)
		if err != nil {
			return err
		}
		if !ok {
			body, refs, message, e := owner.originalEnvelope(ctx, request, lease.Resize)
			if e != nil {
				return e
			}
			field := "text"
			if message {
				field = "content"
			}
			body, e = content.Restore(body, refs, map[string]bool{field: true}, func(id string) (json.RawMessage, error) { return owner.payload(ctx, id) })
			if e != nil {
				return e
			}
			var fields struct{ Text, Content string }
			if json.Unmarshal(body, &fields) != nil {
				return history.ErrNotFound
			}
			if message {
				fields.Text = fields.Content
			}
			out.ResetText()
			_, err = io.WriteString(out, mask()(fields.Text, true))
			return err
		}
		defer text.Close()
		out.ResetText()
		redact := mask()
		if err = text.Stream(ctx, func(b []byte) error { _, e := io.WriteString(out, redact(string(b), false)); return e }); err != nil {
			return err
		}
		_, err = io.WriteString(out, redact("", true))
		return err
	}
	return owner.StreamToolOutput(ctx, origin, source, out, mask)
}
