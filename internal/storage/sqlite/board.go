// Purpose: Index short public facts and authored notes without copying tool output.
// Pattern: Scoped keyset pagination with transactional publication.
// Usage: A root session owns its board. Callers never choose another database.
// Related: internal/storage/sqlite/board_schema.go, internal/storage/sqlite/board_read.go.
package sqlite

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

const boardAccess = `space=? AND CASE tool
 WHEN 'read' THEN origin=?
 WHEN 'channel' THEN origin=? OR EXISTS(SELECT 1 FROM channel_delivery WHERE recipient=? AND post=sequence)
 ELSE (?='' OR branch=? OR EXISTS(SELECT 1 FROM board_grants g WHERE g.branch=? AND g.post=board_posts.sequence) OR EXISTS(SELECT 1 FROM channel_grants g WHERE g.recipient=? AND g.post=board_posts.sequence)) END`

func insertPost(ctx context.Context, tx *sql.Tx, p board.Post) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO board_posts
 (space,branch,author,title,body,tool,status,origin,source,event_key,task)
 VALUES(?,?,?,?,?,?,?,?,?,?,?)
 ON CONFLICT(event_key) DO UPDATE SET source=excluded.source,status=excluded.status
 RETURNING sequence`, p.Space, p.Branch, p.Name, p.Title, p.Body, p.Tool, p.Status, p.Session, p.Source, p.Key, p.Task).Scan(&id)
	return id, err
}
func (s *Store) PublishPost(ctx context.Context, p board.Post) (int64, error) {
	tx, release, err := s.beginWrite(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	defer tx.Rollback()
	id, err := insertPost(ctx, tx, p)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s *Store) BoardPage(ctx context.Context, a board.Actor, q board.Query, before int64) (tool.HistoryPage, error) {
	page := tool.HistoryPage{Items: []tool.HistoryItem{}}
	query := `SELECT sequence,author,title,tool,status,coalesce(parent,0),task FROM board_posts WHERE ` + boardAccess
	args := []any{a.Space, a.Session, a.Session, a.Session, a.Branch, a.Branch, a.Branch, a.Session}
	if before > 0 {
		query += " AND sequence<?"
		args = append(args, before)
	}
	if q.Author != "" {
		query += " AND author=?"
		args = append(args, q.Author)
	}
	if q.Text != "" {
		query += " AND (instr(lower(title),?) OR instr(lower(author),?) OR instr(lower(tool),?)"
		term := strings.ToLower(q.Text)
		args = append(args, term, term, term)
		query += historyOperations("tool", q, &args) + ")"
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY sequence DESC LIMIT 33", args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(page.Items) == 32 {
			page.Next = strings.TrimPrefix(page.Items[31].Ref, board.RefPrefix)
			break
		}
		var id, parent int64
		var it tool.HistoryItem
		if err = rows.Scan(&id, &it.Author, &it.Title, &it.Tool, &it.Status, &parent, &it.Task); err != nil {
			return page, err
		}
		it.Ref = board.RefPrefix + strconv.FormatInt(id, 10)
		it.Reply = parent != 0
		page.Items = append(page.Items, it)
	}
	return page, rows.Err()
}
