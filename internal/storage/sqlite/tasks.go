// Purpose: Persist resumable child identities and explicit evidence grants.
// Pattern: Transactional projection over the parent's existing job ledger.
// Usage: A new attempt changes generation but preserves task identity.
// Related: internal/storage/sqlite/swarm.go, internal/storage/sqlite/board_read.go.
package sqlite

import (
	"context"
	"database/sql"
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
	started, err := tx.ExecContext(ctx, `INSERT INTO swarm_jobs(child,generation,mode,objective,started,status) VALUES(?,?,?,?,?,'running')
 ON CONFLICT(child) DO UPDATE SET generation=excluded.generation,status='running',started=excluded.started,objective=excluded.objective WHERE swarm_jobs.status NOT IN ('completed','running')`, child, generation, t.Mode, t.Objective, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	if n, e := started.RowsAffected(); e != nil || n != 1 {
		return fault.Errorf(diag.SwarmStale)
	}
	if t.ID > 0 {
		res, e := tx.ExecContext(ctx, `UPDATE swarm_tasks SET child=?,legacy=0,scope=?,pending=NULL,attempt=attempt+1,report_floor=coalesce((SELECT max(sequence) FROM board_posts),0) WHERE id=? AND attempt=? AND abandoned=0 AND (child=? OR (child IS NULL AND pending IS NOT NULL)) AND (pending IS NULL OR pending=?)`, child, t.Directory, t.ID, t.Attempt, child, t.Objective)
		if e != nil {
			return e
		}
		if n, e := res.RowsAffected(); e != nil || n != 1 {
			return fault.Errorf(diag.SwarmStale)
		}
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO swarm_tasks(child,scope,members,attempt,shared,report_floor) VALUES(?,?,?,1,?,coalesce((SELECT max(sequence) FROM board_posts),0))`, child, t.Directory, t.Members, t.Shared || t.Directory == "")
		if err != nil {
			return err
		}
	}
	for _, ref := range t.Share {
		id, e := grantID(ctx, tx, ref)
		if e != nil {
			return e
		}
		if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO board_grants(branch,post) VALUES(?,?)", child, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func grantID(ctx context.Context, tx *sql.Tx, ref string) (int64, error) {
	key, ok := strings.CutPrefix(ref, board.RefPrefix)
	id, err := strconv.ParseInt(key, 10, 64)
	if !ok || err != nil || id < 1 {
		return 0, fault.Errorf(diag.HistoryUnavailable)
	}
	var allowed bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM board_posts WHERE sequence=? AND space='Swarm' AND tool IN ('shell','report') AND source>0)`, id).Scan(&allowed)
	if err != nil {
		return 0, err
	}
	if !allowed {
		return 0, fault.Errorf(diag.HistoryUnavailable)
	}
	return id, nil
}
