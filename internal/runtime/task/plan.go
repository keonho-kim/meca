// Purpose: Admit and recover durable work independently of worker sessions.
// Pattern: Topological traversal of the selected task's unfinished dependencies.
// Usage: Swarm binds each returned task to one fresh scheduler attempt.
// Related: internal/storage/sqlite/task_plan.go, internal/commands/teamrequest/resume.go.
package task

import (
	"context"
	"slices"

	"github.com/keonho-kim/meca/internal/agent/work"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// Ledger owns the durable task graph. Plan assigns IDs in submission order
// before publishing the batch. Dependencies in new batches are one-based.
type Ledger interface {
	Plan(context.Context, []work.Task) error
	SuspendedTasks(context.Context) ([]work.Task, error)
	LoadTask(context.Context, int) (work.Task, error)
	CancelTask(context.Context, int) (bool, error)
	AmendTask(context.Context, int, int, string) error
}

func Recover(ctx context.Context, store Ledger, id int) ([]work.Task, error) {
	var path []work.Task
	for id > 0 {
		t, err := store.LoadTask(ctx, id)
		if err != nil {
			return nil, err
		}
		if t.State == "completed" && len(path) > 0 {
			break
		}
		if t.State == "completed" || t.State == "cancelled" || t.ID != id || t.Predecessor >= id {
			return nil, fault.Errorf(diag.SwarmStale)
		}
		path = append(path, t)
		id = t.Predecessor
	}
	slices.Reverse(path)
	return path, nil
}
