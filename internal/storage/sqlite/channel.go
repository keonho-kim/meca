// Purpose: Persist one Swarm message with its scoped recipient set.
// Pattern: Transactional delivery log and a receiver-local checkpoint.
// Usage: Channel endpoints admit the next row and acknowledge with their context.
// Related: internal/storage/sqlite/commit.go, internal/agent/channel/delivery.go.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"
)

const channelSchema = `
CREATE TABLE channel_delivery(
 recipient TEXT NOT NULL, post INTEGER NOT NULL REFERENCES board_posts(sequence),
 urgent INTEGER NOT NULL, PRIMARY KEY(recipient,post)
) WITHOUT ROWID;
CREATE TABLE channel_cursor(id INTEGER PRIMARY KEY CHECK(id=1),position INTEGER NOT NULL);
`

func (s *Store) Send(ctx context.Context, p board.Post, recipients []string, urgent bool) (int64, error) {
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
	for _, name := range recipients {
		if key, ok := strings.CutPrefix(name, "task/"); ok && p.Branch != "" {
			// Persist the satisfied dependency in the same transaction as delivery.
			if _, err = tx.ExecContext(ctx, `UPDATE swarm_tasks SET predecessor=NULL WHERE id=? AND after_report AND predecessor=(SELECT id FROM swarm_tasks WHERE child=?)`, key, p.Branch); err != nil {
				return 0, err
			}
		}
		if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO channel_delivery VALUES(?,?,?)", name, id, urgent); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func (s *Store) BindRecipient(ctx context.Context, pending, session string) error {
	tx, release, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer release()
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO channel_delivery SELECT ?,post,urgent FROM channel_delivery WHERE recipient=?", session, pending); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ChannelCursor(ctx context.Context) (int64, error) {
	var pos int64
	err := s.db.QueryRowContext(ctx, "SELECT coalesce((SELECT position FROM channel_cursor),0)").Scan(&pos)
	return pos, err
}

func (s *Store) NextDelivery(ctx context.Context, session string, after int64) (board.Delivery, error) {
	var d board.Delivery
	err := s.db.QueryRowContext(ctx, `SELECT post,author,body,urgent FROM channel_delivery JOIN board_posts ON sequence=post
 WHERE recipient=? AND post>? ORDER BY post LIMIT 1`, session, after).Scan(&d.Sequence, &d.Author, &d.Text, &d.Urgent)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return d, err
}
