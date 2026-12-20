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
	"github.com/keonho-kim/meca/internal/storage/history"
)

const boardAccess = `space=? AND (?='' OR (branch='' AND tool='post') OR branch=?)`

func insertPost(ctx context.Context, tx *sql.Tx, p board.Post) (int64, error) {
	if p.Parent > 0 {
		var branch string
		var task int
		err := tx.QueryRowContext(ctx, "SELECT branch,task FROM board_posts WHERE sequence=? AND "+boardAccess, p.Parent, p.Space, p.Branch, p.Branch).Scan(&branch, &task)
		if err != nil {
			return 0, history.ErrNotFound
		}
		if branch != "" && p.Branch == "" {
			p.Branch = branch
			p.Task = task
		}
	}
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO board_posts
 (space,branch,author,title,body,tool,status,parent,origin,source,event_key,task)
 VALUES(?,?,?,?,?,?,?,nullif(?,0),?,?,?,?)
 ON CONFLICT(event_key) DO UPDATE SET source=excluded.source,status=excluded.status
 RETURNING sequence`, p.Space, p.Branch, p.Name, p.Title, p.Body, p.Tool, p.Status, p.Parent, p.Session, p.Source, p.Key, p.Task).Scan(&id)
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
	args := []any{a.Space, a.Branch, a.Branch}
	if before > 0 {
		query += " AND sequence<?"
		args = append(args, before)
	}
	if q.Parent > 0 {
		query += " AND parent=?"
		args = append(args, q.Parent)
	}
	if q.Author != "" {
		query += " AND author=?"
		args = append(args, q.Author)
	}
	if q.Text != "" {
		query += " AND (instr(lower(title),?) OR instr(lower(author),?) OR instr(lower(tool),?))"
		term := strings.ToLower(q.Text)
		args = append(args, term, term, term)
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
