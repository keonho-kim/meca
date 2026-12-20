// Purpose: Allocate durable names within one conversation tree and index shared evidence.
// Pattern: SQLite registration transaction and additive schema revision.
// Usage: Requests and Team registration use the same unique name registry.
// Related: internal/storage/sqlite/team_registration.go, internal/agent/identity/names.go.
package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/keonho-kim/meca/internal/agent/identity"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const boardSchema = `
CREATE TABLE board_agents(
 session TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE COLLATE NOCASE
) WITHOUT ROWID;
INSERT INTO board_agents SELECT session_id,agent_id FROM team_members;
CREATE TABLE board_posts(
 sequence INTEGER PRIMARY KEY,
 space TEXT NOT NULL, branch TEXT NOT NULL, author TEXT NOT NULL,
 title TEXT NOT NULL, body TEXT NOT NULL DEFAULT '',
 tool TEXT NOT NULL, status TEXT NOT NULL DEFAULT '',
 parent INTEGER REFERENCES board_posts(sequence),
 origin TEXT NOT NULL, source INTEGER NOT NULL,
 event_key TEXT NOT NULL UNIQUE, task INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX board_by_author ON board_posts(author,sequence);
CREATE INDEX board_by_parent ON board_posts(parent,sequence) WHERE parent IS NOT NULL;
`

func (s *Store) AgentName(ctx context.Context, session string) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, "SELECT name FROM board_agents WHERE session=?", session).Scan(&name)
	if err == nil && !identity.ValidName(name) {
		return "", fault.Errorf(diag.SqliteInvalidPublicSender)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return name, err
	}
	tx, release, err := s.beginWrite(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	defer tx.Rollback()
	name, err = reserveAgent(ctx, tx, session)
	if err != nil {
		return "", err
	}
	return name, tx.Commit()
}

func reserveAgent(ctx context.Context, tx *sql.Tx, session string) (string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT session,name FROM board_agents")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var used []string
	for rows.Next() {
		var id, name string
		if err = rows.Scan(&id, &name); err != nil {
			return "", err
		}
		if !identity.ValidName(name) {
			return "", fault.Errorf(diag.SqliteInvalidPublicSender)
		}
		if id == session {
			return name, nil
		}
		used = append(used, name)
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	name, err := identity.Choose(used)
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO board_agents(session,name) VALUES(?,?)", session, name)
	return name, err
}
