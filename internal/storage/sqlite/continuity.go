// Purpose: Connect pre-task child journals and project saved assignments on reopen.
// Pattern: Additive migration followed by read-only, bounded metadata projection.
// Usage: Upgrade holds the exclusive installation lease. Opening a board starts no workers.
// Related: internal/storage/sqlite/task_plan.go, internal/storage/sqlite/migration_runner.go.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/work"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

const continuitySchema = `
ALTER TABLE swarm_tasks ADD COLUMN legacy INTEGER NOT NULL DEFAULT 0;
CREATE INDEX board_by_branch ON board_posts(branch,tool,sequence);
CREATE TABLE channel_grants(recipient TEXT NOT NULL,post INTEGER NOT NULL REFERENCES board_posts(sequence) ON DELETE CASCADE, PRIMARY KEY(recipient,post)) WITHOUT ROWID;
`

func connectLegacyTasks(ctx context.Context, tx *sql.Tx, path, id string) error {
	rows, err := tx.QueryContext(ctx, `SELECT j.child,j.mode,j.objective='' FROM swarm_jobs j LEFT JOIN swarm_tasks t USING(child) WHERE t.id IS NULL ORDER BY j.started,j.child`)
	if err != nil {
		return err
	}
	type entry struct {
		child, mode string
		empty       bool
	}
	var jobs []entry
	for rows.Next() {
		var j entry
		if err = rows.Scan(&j.child, &j.mode, &j.empty); err != nil {
			rows.Close()
			return err
		}
		jobs = append(jobs, j)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, j := range jobs {
		if !sessionstate.ValidID(j.child) {
			return fault.Errorf(diag.SwarmStale)
		}
		dir := filepath.Dir(path)
		childPath := filepath.Join(dir, ".team", id, filepath.Base(dir), j.child+".db")
		var objective *string
		var members int
		// A missing private store cannot be recreated from the parent's title.
		if info, e := os.Lstat(childPath); e == nil {
			if !info.Mode().IsRegular() {
				return fault.Errorf(diag.SwarmStale)
			}
			child, e := connect(ctx, childPath, true)
			if e != nil {
				return e
			}
			var text string
			e = child.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM team_members),coalesce((SELECT json_extract(body,'$.content') FROM messages WHERE role='user' ORDER BY sequence LIMIT 1),'') FROM sessions WHERE id=?`, j.child).Scan(&members, &text)
			if e = errors.Join(e, child.Close()); e != nil {
				return e
			}
			if j.empty && text != "" {
				objective = &text
			}
		} else if !os.IsNotExist(e) {
			return e
		}
		if j.mode == "team" {
			members = max(2, members)
		} else {
			members = 0
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO swarm_tasks(child,scope,members,attempt,shared,legacy,pending) VALUES(?,'',?,1,1,1,?)`, j.child, members, objective); err != nil {
			return err
		}
	}
	return nil
}

// SavedAssignments loads titles and identifiers only. Full instructions remain in the ledger.
func (s *Store) SavedAssignments(ctx context.Context) ([]work.Assignment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.id, t.attempt, coalesce(t.handoff,0), t.members, coalesce(j.started,''), coalesce(substr(coalesce(t.pending,j.objective),1,256),''),`+taskState+`,
 coalesce((SELECT author FROM board_posts WHERE branch=t.child AND tool='report' ORDER BY sequence DESC LIMIT 1),
 (SELECT name FROM board_agents WHERE session=t.child),''),
 coalesce((SELECT sequence FROM board_posts WHERE branch=t.child AND tool='report' AND sequence>t.report_floor ORDER BY sequence DESC LIMIT 1),0)`+taskRows+` ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []work.Assignment
	for rows.Next() {
		var a work.Assignment
		var id, n int
		var report int64
		var started string
		if err = rows.Scan(&id, &a.Attempt, &a.SourceTask, &n, &started, &a.Title, &a.Status, &a.Author, &report); err != nil {
			return nil, err
		}
		a.Slot, a.ID, a.Revision = uint32(len(out)+1), work.TaskKey(id), 1
		a.Mode = "single"
		if n >= 2 {
			a.Mode = "team"
		}
		a.Status = work.RestoredState(a.Status)
		if a.Status == "completed" && report > 0 {
			a.Progress = board.RefPrefix + strconv.FormatInt(report, 10)
		}
		if start, e := time.Parse(time.RFC3339Nano, started); e == nil {
			a.Time = start.Local().Format("15:04:05")
		}
		a.Updated = a.Time
		out = append(out, a)
	}
	return out, rows.Err()
}
