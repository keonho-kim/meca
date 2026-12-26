// Purpose: Forward committed child evidence without replaying its originating effect.
// Pattern: Transactional outbox using the otherwise private child index.
// Usage: Commit forwards new references. Reopening a child repairs incomplete deliveries.
// Related: internal/storage/sqlite/board.go, internal/storage/sqlite/commit.go.
package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/record"
)

func (s *Store) evidenceRoot() *Store {
	if s.room != nil {
		if s.room.boardRoot != nil {
			return s.room.boardRoot
		}
		return s.room
	}
	return s.boardRoot
}

func (s *Store) publishEvidence(ctx context.Context, records []record.Entry) error {
	root := s.evidenceRoot()
	if root == nil {
		return nil
	}
	for _, r := range records {
		p := r.Board
		if p == nil || p.Source <= 0 {
			continue
		}
		if err := s.forwardEvidence(ctx, root, p); err != nil {
			return err
		}
		if r.MessageReceipt != nil {
			// Inline posts have no block-stream sequence. Their board handle
			// still belongs to the writer and is readable through History.
			r.MessageReceipt.Session = p.Session
			r.MessageReceipt.BoardPost = p.Published
		}
	}
	return nil
}

// The unique event key covers the crash window between publication and cleanup.
func (s *Store) forwardEvidence(ctx context.Context, root *Store, p *board.Post) error {
	id, err := root.PublishPost(ctx, *p)
	if err != nil {
		return err
	}
	p.Published = id
	_, err = s.execWrite(ctx, "DELETE FROM board_posts WHERE event_key=? AND source=?", p.Key, p.Source)
	return err
}

func (s *Store) resumeEvidence(ctx context.Context) error {
	root := s.evidenceRoot()
	for root != nil {
		var p board.Post
		p.Session = s.session.ID
		err := s.db.QueryRowContext(ctx, `SELECT space,branch,author,title,tool,status,source,event_key,task
            FROM board_posts WHERE origin=? AND source>0 ORDER BY sequence LIMIT 1`, p.Session).
			Scan(&p.Space, &p.Branch, &p.Name, &p.Title, &p.Tool, &p.Status, &p.Source, &p.Key, &p.Task)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = s.forwardEvidence(ctx, root, &p); err != nil {
			return err
		}
	}
	return nil
}
