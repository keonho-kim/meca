// Purpose: Commit a dependency graph before launching any process or model.
// Pattern: Parent-owned task identity with nullable child and generation-scoped results.
// Usage: Queue admission writes only pending data. Launch moves the objective to the job.
// Related: internal/storage/sqlite/tasks.go, internal/runtime/task/plan.go.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/work"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const planSchema = `
ALTER TABLE swarm_tasks RENAME TO launched_tasks;
CREATE TABLE swarm_tasks(
 id INTEGER PRIMARY KEY, child TEXT UNIQUE REFERENCES swarm_jobs(child),
 scope TEXT NOT NULL, members INTEGER NOT NULL,
 pending TEXT, predecessor INTEGER REFERENCES swarm_tasks(id),
 after_report INTEGER NOT NULL DEFAULT 0, handoff INTEGER REFERENCES swarm_tasks(id),
 grants TEXT NOT NULL DEFAULT '[]', attempt INTEGER NOT NULL DEFAULT 0
);
INSERT INTO swarm_tasks(id,child,scope,members,attempt) SELECT id,child,scope,members,1 FROM launched_tasks;
DROP TABLE launched_tasks;`

func (s *Store) Plan(ctx context.Context, tasks []work.Task, contract string) error {
	tx, release, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer release()
	defer tx.Rollback()
	for i := range tasks {
		t := &tasks[i]
		dep := t.Predecessor
		if dep < 0 || dep > i {
			return fault.Errorf(diag.SwarmStale)
		}
		if dep > 0 {
			dep = tasks[dep-1].ID
		}
		refs, err := json.Marshal(t.Share)
		if err != nil {
			return err
		}
		for _, ref := range t.Share {
			if strings.HasPrefix(ref, "image:") {
				continue
			}
			if _, err = grantID(ctx, tx, ref); err != nil {
				return err
			}
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO swarm_tasks(scope,members,pending,predecessor,after_report,handoff,grants,shared)
 VALUES(?,?,?,nullif(?,0),?,nullif(?,0),?,?) RETURNING id`, t.Directory, t.Members, t.Objective, dep, t.AfterReport, t.Handoff, string(refs), t.Shared || t.Directory == "").Scan(&t.ID)
		if err != nil {
			return err
		}
	}
	if contract != "" && len(tasks) > 0 {
		// A shared specification is neither a steering message nor a report.
		// Attach it to the durable task addresses before workers can launch.
		author, err := reserveAgent(ctx, tx, s.session.ID)
		if err != nil {
			return err
		}
		p := board.Post{Actor: board.Actor{Space: work.Swarm.String(), Session: s.session.ID, Name: author}, Tool: "contract", Title: board.Title(contract), Body: contract, Key: "contract/" + work.TaskKey(tasks[0].ID)}
		id, err := insertPost(ctx, tx, p)
		if err != nil {
			return err
		}
		for _, t := range tasks {
			if _, err = tx.ExecContext(ctx, "INSERT INTO channel_grants(recipient,post) VALUES(?,?)", work.TaskKey(t.ID), id); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

const taskRows = ` FROM swarm_tasks t LEFT JOIN swarm_jobs j USING(child) `
const taskState = `CASE WHEN t.abandoned THEN 'cancelled' WHEN t.legacy AND j.status='cancelled' THEN 'suspended' ELSE coalesce(j.status,CASE WHEN t.pending IS NULL THEN 'cancelled' ELSE 'queued' END) END`

func (s *Store) SuspendedTasks(ctx context.Context) ([]work.Task, error) {
	tasks, err := s.reconcileChildren(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,t.legacy,coalesce(t.child,''),substr(coalesce(t.pending,j.objective),1,161),t.members,`+taskState+`,coalesce(t.predecessor,0)`+taskRows+`
 WHERE `+taskState+` IN ('queued','running','suspended','failed') AND coalesce(t.pending,j.objective)<>'' ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t work.Task
		if err = rows.Scan(&t.ID, &t.Legacy, &t.Session, &t.Objective, &t.Members, &t.State, &t.Predecessor); err != nil {
			return nil, err
		}
		t.Mode = "single"
		if t.Members >= 2 {
			t.Mode = "team"
		}
		t.State = work.RestoredState(t.State)
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

// LastTaskID lets a parent address earlier work without copying old objectives.
func (s *Store) LastTaskID(ctx context.Context) (int, error) {
	var id int
	err := s.db.QueryRowContext(ctx, "SELECT coalesce(max(id),0) FROM swarm_tasks").Scan(&id)
	return id, err
}

func (s *Store) LoadTask(ctx context.Context, id int) (work.Task, error) {
	var t work.Task
	var refs string
	err := s.db.QueryRowContext(ctx, `SELECT t.id,t.legacy,coalesce(t.child,''),coalesce(j.mode,CASE WHEN t.members>=2 THEN 'team' ELSE 'single' END),
 coalesce(t.pending,j.objective,''),t.scope,t.members,t.attempt,
 t.shared,coalesce(t.predecessor,0),t.after_report,coalesce(t.handoff,0),t.grants,
 coalesce((SELECT p.body FROM channel_grants g JOIN board_posts p ON p.sequence=g.post WHERE g.recipient=? AND p.tool='contract'),''),`+taskState+`,
 coalesce((SELECT sequence FROM board_posts WHERE branch=t.child AND tool='report' AND sequence>t.report_floor ORDER BY sequence DESC LIMIT 1),0)
 `+taskRows+" WHERE t.id=?", work.TaskKey(id), id).Scan(&t.ID, &t.Legacy, &t.Session, &t.Mode, &t.Objective, &t.Directory, &t.Members, &t.Attempt, &t.Shared, &t.Predecessor, &t.AfterReport, &t.Handoff, &refs, &t.Contract, &t.State, &t.Report)
	if errors.Is(err, sql.ErrNoRows) {
		err = fault.Errorf(diag.SwarmStale)
	}
	if err == nil {
		err = json.Unmarshal([]byte(refs), &t.Share)
	}
	return t, err
}
