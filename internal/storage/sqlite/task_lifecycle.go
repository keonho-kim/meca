// Purpose: Preserve task intent, cancel dependent work and settle orphaned attempts.
// Pattern: Generation-guarded reconciliation against the child journal.
// Usage: The parent owns its session lease when opening a new Swarm request.
// Related: internal/storage/sqlite/task_plan.go, internal/storage/sqlite/board_delivery.go.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"

	"github.com/keonho-kim/meca/internal/agent/work"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const lifecycleSchema = `
ALTER TABLE swarm_tasks ADD COLUMN shared INTEGER NOT NULL DEFAULT 1;
ALTER TABLE swarm_tasks ADD COLUMN abandoned INTEGER NOT NULL DEFAULT 0;
ALTER TABLE swarm_tasks ADD COLUMN report_floor INTEGER NOT NULL DEFAULT 0;
CREATE INDEX task_predecessor ON swarm_tasks(predecessor) WHERE predecessor IS NOT NULL;
UPDATE swarm_tasks AS t SET predecessor=NULL WHERE after_report AND EXISTS(
 SELECT 1 FROM channel_delivery d JOIN board_posts p ON p.sequence=d.post
 WHERE d.recipient='task/'||t.id AND p.branch=(SELECT child FROM swarm_tasks WHERE id=t.predecessor));
WITH RECURSIVE stopped(id) AS (
 SELECT id FROM swarm_tasks LEFT JOIN swarm_jobs USING(child)
 WHERE status='cancelled' OR (child IS NULL AND pending IS NULL)
 UNION SELECT t.id FROM swarm_tasks t JOIN stopped ON t.predecessor=stopped.id
) UPDATE swarm_tasks SET abandoned=1,pending=NULL WHERE id IN stopped;`

// AmendTask stages a direction before launch. A follow-up has its own
// attempt on the same worker. Earlier reports and their grants stay valid.
func (s *Store) AmendTask(ctx context.Context, id, attempt int, objective string) error {
	if strings.TrimSpace(objective) == "" {
		return fault.Errorf(diag.SwarmStale)
	}
	tx, release, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer release()
	defer tx.Rollback()
	var child string
	err = tx.QueryRowContext(ctx, `UPDATE swarm_tasks SET pending=? WHERE id=? AND attempt=? AND abandoned=0 AND
 (child IS NULL OR child IN (SELECT child FROM swarm_jobs WHERE status IN ('suspended','failed')
 OR (status='completed' AND objective<>?) OR (legacy AND status='cancelled'))) RETURNING coalesce(child,'')`, objective, id, attempt, objective).Scan(&child)
	if errors.Is(err, sql.ErrNoRows) {
		return fault.Errorf(diag.SwarmStale)
	}
	if err != nil {
		return err
	}
	if child != "" {
		result, e := tx.ExecContext(ctx, "UPDATE swarm_jobs SET status='suspended' WHERE child=? AND status='completed'", child)
		if e != nil {
			return e
		}
		changed, e := result.RowsAffected()
		if e != nil {
			return e
		}
		if changed == 1 {
			if err = freezePriorReport(ctx, tx, id, child); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// A consumer already waiting for the previous generation owns its result,
// even if the producer resumes or the parent stops before the consumer starts.
func freezePriorReport(ctx context.Context, tx *sql.Tx, id int, child string) error {
	var report int64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(sequence),0) FROM board_posts
 WHERE branch=? AND tool='report' AND source>0 AND sequence>(SELECT report_floor FROM swarm_tasks WHERE id=?)`, child, id).Scan(&report); err != nil {
		return err
	}
	var ref any
	if report > 0 {
		ref = board.RefPrefix + strconv.FormatInt(report, 10)
	}
	_, err := tx.ExecContext(ctx, `UPDATE swarm_tasks SET
 grants=CASE WHEN ?2 IS NULL OR child IS NOT NULL THEN grants ELSE
 json_insert(CASE WHEN json_type(grants)='array' THEN grants ELSE '[]' END,'$[#]',?2) END,
 predecessor=nullif(predecessor,?1), after_report=CASE WHEN predecessor=?1 THEN 0 ELSE after_report END,
 handoff=CASE WHEN child IS NULL THEN nullif(handoff,?1) ELSE handoff END
 WHERE abandoned=0 AND (predecessor=?1 OR (child IS NULL AND handoff=?1))`, id, ref)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE swarm_tasks SET predecessor=NULL, after_report=0,
 report_floor=coalesce((SELECT max(sequence) FROM board_posts),0) WHERE id=?`, id)
	return err
}

// An early report removes its edge at commit. Only still-dependent work is stopped.
// A committed final report wins a race with stop, even before its child settles.
func (s *Store) CancelTask(ctx context.Context, id int) (bool, error) {
	result, err := s.execWrite(ctx, `WITH RECURSIVE stopped(id) AS (
 SELECT t.id FROM swarm_tasks t LEFT JOIN swarm_jobs j USING(child)
 WHERE t.id=? AND coalesce(j.status,'queued')!='completed'
 AND (coalesce(j.status,'queued')!='running' OR NOT EXISTS (
 SELECT 1 FROM board_posts p WHERE p.branch=t.child AND p.tool='report' AND p.source>0 AND p.sequence>t.report_floor))
 UNION SELECT t.id FROM swarm_tasks t JOIN stopped ON t.predecessor=stopped.id
 ) UPDATE swarm_tasks SET abandoned=1,pending=NULL WHERE id IN stopped`, id)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// Only an unclosed generation needs a private journal opened. The child's
// final report is committed with its answer before it is forwarded.
func (s *Store) reconcileChildren(ctx context.Context) ([]work.Task, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,j.child,j.generation,t.abandoned FROM swarm_tasks t JOIN swarm_jobs j USING(child) WHERE j.status='running'`)
	if err != nil {
		return nil, err
	}
	type attempt struct {
		id                int
		child, generation string
		stopped           bool
	}
	var pending []attempt
	for rows.Next() {
		var a attempt
		if err = rows.Scan(&a.id, &a.child, &a.generation, &a.stopped); err != nil {
			rows.Close()
			return nil, err
		}
		pending = append(pending, a)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	var completed []work.Task
	for _, a := range pending {
		t, err := s.reconcileChild(ctx, a.id, a.child, a.generation, a.stopped)
		if err != nil {
			return nil, err
		}
		if t.Report > 0 {
			completed = append(completed, t)
		}
	}
	return completed, nil
}

func (s *Store) reconcileChild(ctx context.Context, id int, childID, generation string, stopped bool) (out work.Task, err error) {
	catalog, err := s.teamSessions()
	if err != nil {
		return out, err
	}
	child, err := catalog.Open(ctx, s.session.ProjectRoot, childID)
	if err != nil {
		return out, err
	}
	lease, err := child.LeaseSession()
	if err != nil {
		return out, errors.Join(err, child.Close())
	}
	defer func() { err = errors.Join(err, child.Close(), lease.Close()) }()
	child.boardRoot = s
	if err = child.resumeEvidence(ctx); err != nil {
		return out, err
	}
	var report int64
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(sequence),0) FROM board_posts
 WHERE branch=? AND tool='report' AND source>0 AND sequence>(SELECT report_floor FROM swarm_tasks WHERE id=?)`, childID, id).Scan(&report)
	if err != nil {
		return out, err
	}
	usage, err := child.TokenUsage(ctx, childID)
	if err != nil {
		return out, err
	}
	status := "suspended"
	if stopped {
		status = "cancelled"
	} else if report > 0 {
		status = "completed"
		out = work.Task{ID: id, State: status, Report: report}
	}
	return out, s.FinishSwarmChild(ctx, childID, generation, status, &usage)
}
