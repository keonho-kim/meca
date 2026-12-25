// Purpose: Persist resumable child identities and explicit evidence grants.
// Pattern: Transactional projection over the parent's existing job ledger.
// Usage: A new attempt changes generation but preserves task identity.
// Related: internal/storage/sqlite/swarm.go, internal/storage/sqlite/board_read.go.
package sqlite

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/work"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const taskSchema = `
ALTER TABLE swarm_jobs ADD COLUMN details TEXT NOT NULL DEFAULT '{}';
CREATE TABLE IF NOT EXISTS swarm_tasks(
 id INTEGER PRIMARY KEY, child TEXT NOT NULL UNIQUE REFERENCES swarm_jobs(child),
 scope TEXT NOT NULL, members INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS board_grants(
 branch TEXT NOT NULL REFERENCES swarm_jobs(child),
 post INTEGER NOT NULL REFERENCES board_posts(sequence) ON DELETE CASCADE,
 PRIMARY KEY(branch,post)
) WITHOUT ROWID;`

func (s *Store) startTask(ctx context.Context, t work.Task, child, generation string) error {
	tx, release, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer release()
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO swarm_jobs(child,generation,mode,objective,started,status) VALUES(?,?,?,?,?,'running')
 ON CONFLICT(child) DO UPDATE SET generation=excluded.generation,status='running',started=excluded.started,objective=excluded.objective`, child, generation, t.Mode, t.Objective, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO swarm_tasks(child,scope,members) VALUES(?,?,?)
 ON CONFLICT(child) DO UPDATE SET scope=excluded.scope,members=max(swarm_tasks.members,excluded.members)`, child, t.Directory, t.Members)
	if err != nil {
		return err
	}
	for _, ref := range t.Share {
		key, ok := strings.CutPrefix(ref, board.RefPrefix)
		id, e := strconv.ParseInt(key, 10, 64)
		if !ok || e != nil || id < 1 {
			return fault.Errorf(diag.HistoryUnavailable)
		}
		// Only share public, committed Swarm evidence. Never delegate access to
		// private reads or messages simply because a string resembles a handle.
		res, e := tx.ExecContext(ctx, `INSERT INTO board_grants(branch,post)
    SELECT ?,sequence FROM board_posts WHERE sequence=? AND space='Swarm' AND tool IN ('shell','report') AND source>0
    ON CONFLICT DO UPDATE SET post=excluded.post`, child, id)
		if e != nil {
			return e
		}
		if n, e := res.RowsAffected(); e != nil || n != 1 {
			return fault.Errorf(diag.HistoryUnavailable)
		}
	}
	return tx.Commit()
}

// SuspendedTasks runs under the exclusive parent session lease, before any
// worker starts. A stale running generation represents an unclean exit.
func (s *Store) SuspendedTasks(ctx context.Context) ([]work.Task, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,t.child,j.mode,substr(j.objective,1,161),t.scope,t.members FROM swarm_tasks t JOIN swarm_jobs j USING(child)
  WHERE j.status IN ('running','suspended','failed') AND j.objective<>'' ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []work.Task
	for rows.Next() {
		var t work.Task
		if err = rows.Scan(&t.ID, &t.Session, &t.Mode, &t.Objective, &t.Directory, &t.Members); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

// TaskObjective hydrates only the selected task, after checking its current status.
func (s *Store) TaskObjective(ctx context.Context, child string) (string, error) {
	var text string
	err := s.db.QueryRowContext(ctx, `SELECT objective FROM swarm_jobs WHERE child=? AND status IN ('running','suspended','failed')`, child).Scan(&text)
	return text, err
}
