// Purpose: Persist private child identity, completion status and usage in the parent journal.
// Pattern: SQLite resource owner.
// Usage: The command composition root opens isolated workers and records their final usage.
// Related: internal/storage/sqlite/schema.go, cmd/meca/team.go, internal/storage/sqlite/usage.go.
package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	json "github.com/goccy/go-json"
	"github.com/keonho-kim/meca/internal/agent/work"

	"github.com/keonho-kim/meca/internal/agent/model"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

// Keep the published 29.swarm checksum stable.
const swarmTable = `
CREATE TABLE IF NOT EXISTS session_options(
 singleton INTEGER PRIMARY KEY CHECK(singleton=1), swarm INTEGER NOT NULL DEFAULT 0,
 title TEXT NOT NULL DEFAULT '', pinned INTEGER NOT NULL DEFAULT 0
);
INSERT OR IGNORE INTO session_options(singleton) VALUES(1);
` + jobsTable

const costCoverage = `ALTER TABLE swarm_jobs ADD COLUMN cost_partial INTEGER NOT NULL DEFAULT 0 CHECK(cost_partial IN (0,1));`

const swarmCosts = `ALTER TABLE swarm_jobs ADD COLUMN costs TEXT NOT NULL DEFAULT '[]';`

const jobsTable = `CREATE TABLE IF NOT EXISTS swarm_jobs(
 child TEXT PRIMARY KEY, generation TEXT NOT NULL, mode TEXT NOT NULL, objective TEXT NOT NULL,
 started TEXT NOT NULL, status TEXT NOT NULL, input INTEGER NOT NULL DEFAULT 0,
 output INTEGER NOT NULL DEFAULT 0,cost REAL, cache_read INTEGER NOT NULL DEFAULT 0,cache_write INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
`

func (s *Store) OpenSwarmChild(ctx context.Context, task work.Task) (*Store, *SessionLease, string, error) {
	id, mode := task.Session, task.Mode
	catalog, err := s.teamSessions()
	if err != nil {
		return nil, nil, "", err
	}
	var child *Store
	if id == "" {
		child, err = catalog.Create(ctx, s.session.ProjectRoot, s.session.DisplayRoot)
	} else {
		var existing string
		if !sessionstate.ValidID(id) {
			return nil, nil, "", fault.Errorf(diag.SwarmStale)
		}
		err = s.db.QueryRowContext(ctx, "SELECT mode FROM swarm_jobs JOIN swarm_tasks USING(child) WHERE child=? AND id=? AND attempt=? AND abandoned=0", id, task.ID, task.Attempt).Scan(&existing)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, "", err
		}
		if err != nil || existing != mode {
			return nil, nil, "", fault.Errorf(diag.SwarmStale)
		}
		child, err = catalog.Open(ctx, s.session.ProjectRoot, id)
	}
	if err != nil {
		return nil, nil, "", err
	}
	lease, err := child.LeaseSession()
	if err != nil {
		return nil, nil, "", errors.Join(err, child.Close())
	}
	child.boardRoot = s
	if id != "" {
		if err = child.resumeEvidence(ctx); err != nil {
			return nil, nil, "", errors.Join(err, child.Close(), lease.Close())
		}
	}
	gen := rand.Text()
	err = s.startTask(ctx, task, child.session.ID, gen)
	if err != nil {
		return nil, nil, "", errors.Join(err, child.Close(), lease.Close())
	}
	return child, lease, gen, nil
}

func (s *Store) FinishSwarmChild(ctx context.Context, id, generation, status string, u *model.TokenUsage) error {
	// A failed read must not replace a resumed child's last durable balance with zeros.
	var result sql.Result
	var err error
	if u == nil {
		result, err = s.execWrite(ctx, "UPDATE swarm_jobs SET status=?,cost_partial=1 WHERE child=? AND generation=? AND status='running'", status, id, generation)
	} else {
		if err := u.CheckTotals(); err != nil {
			return err
		}
		detail, e := json.Marshal(u.Breakdown)
		if e != nil {
			return e
		}
		costs, encodeErr := json.Marshal(u.Costs)
		if encodeErr != nil {
			return encodeErr
		}
		result, err = s.execWrite(ctx, "UPDATE swarm_jobs SET status=?,input=?,output=?,cost=?,cache_read=?,cache_write=?,cost_partial=?,costs=?,details=? WHERE child=? AND generation=? AND status='running'", status, u.Input, u.Output, u.Cost, u.CacheRead, u.CacheWrite, u.CostPartial, string(costs), string(detail), id, generation)
	}
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if n != 1 {
		return errors.Join(err, fault.Errorf(diag.SwarmStale))
	}
	return err
}

func (s *Store) withChildUsage(ctx context.Context, own model.TokenUsage) (model.TokenUsage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT input,output,cost,cache_read,cache_write,cost_partial,costs,details FROM swarm_jobs`)
	if err != nil {
		return model.TokenUsage{}, err
	}
	defer rows.Close()
	total := own.Clone()
	for rows.Next() {
		var u model.TokenUsage
		var costs, detail sql.RawBytes
		if err := rows.Scan(&u.Input, &u.Output, &u.Cost, &u.CacheRead, &u.CacheWrite, &u.CostPartial, &costs, &detail); err != nil {
			return model.TokenUsage{}, err
		}
		if err := json.Unmarshal(detail, &u.Breakdown); err != nil {
			return model.TokenUsage{}, err
		}
		if err := json.Unmarshal(costs, &u.Costs); err != nil {
			return model.TokenUsage{}, err
		}
		if err := u.CheckTotals(); err != nil {
			return model.TokenUsage{}, err
		}
		total.Accumulate(u)
	}
	if err := rows.Err(); err != nil {
		return model.TokenUsage{}, err
	}
	if total.Cost == nil {
		total.CostPartial = false
	}
	return total, total.CheckTotals()
}
