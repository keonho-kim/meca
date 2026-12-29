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
	Plan(ctx context.Context, tasks []work.Task, contract string) error
	SuspendedTasks(context.Context) ([]work.Task, error)
	LastTaskID(context.Context) (int, error)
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
		if t.State == work.Cancelled || t.State == work.Running || t.ID != id || t.Predecessor >= id {
			return nil, fault.Errorf(diag.SwarmStale)
		}
		// Only the requested task may receive a new direction. Its earlier
		// prerequisites and already-completed effects are never replayed.
		if t.State == "completed" {
			if len(path) == 0 {
				return []work.Task{t}, nil
			}
			break
		}
		path = append(path, t)
		id = t.Predecessor
	}
	slices.Reverse(path)
	return path, nil
}
