// Purpose: Identify one durable objective across runs, peers and re-entry.
// Pattern: Immutable scope shared by all checkpoints of the same attempt.
// Usage: A child overrides the parent identity with its durable assignment.
// Related: internal/agent/session/request.go, internal/agent/team/room.go.
package record

import (
	"context"
	"crypto/rand"

	"github.com/keonho-kim/meca/internal/agent/work"
)

type Attempt struct {
	ID     string    `json:"id"`
	Number int       `json:"number"`
	Mode   work.Mode `json:"mode"`
}
type taskKey struct{}

func CurrentTask(ctx context.Context) *Attempt {
	a, _ := ctx.Value(taskKey{}).(*Attempt)
	return a
}

func WithAssignment(ctx context.Context, id string, number int, mode work.Mode) context.Context {
	return context.WithValue(ctx, taskKey{}, &Attempt{ID: id, Number: number, Mode: mode})
}

// An unanswered turn can continue the same objective. Mode changes start a
// fresh task. Legacy checkpoints have a run identifier but no attempt number.
func BeginTask(ctx context.Context, mode work.Mode, prior *Checkpoint) context.Context {
	if CurrentTask(ctx) != nil {
		return ctx
	}
	if prior != nil && (prior.Status == Interrupted || prior.Status == Running || prior.Status == Stopped) {
		if prior.Task == nil {
			return WithAssignment(ctx, prior.ID, 2, mode)
		}
		if prior.Task.Mode == mode {
			return WithAssignment(ctx, prior.Task.ID, prior.Task.Number+1, mode)
		}
	}
	return WithAssignment(ctx, "task_"+rand.Text(), 1, mode)
}
