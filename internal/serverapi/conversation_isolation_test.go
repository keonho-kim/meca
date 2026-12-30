// Purpose: Verify executing conversation identity across selection and snapshot reads.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/serverapi.
// Related: internal/commands/server/lifecycle.go, internal/commands/server/events.go, api/meca/v1/state.proto.
package serverapi

import (
	"context"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
)

func TestNativeSelectionDoesNotReassignTask(t *testing.T) {
	f := newFixture(t, modeltest.Generator(func(ctx context.Context, _ model.Request, _ func(model.Event) error) error {
		<-ctx.Done()
		return ctx.Err()
	}))
	task, cursor := startNativeTask(t, f, "owned-session-task", "wait")
	selected, err := f.app.Select(deadline(t), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if selected.Session.ID == task.Session || selected.Execution.Session.ID != task.Session {
		t.Fatal("selection changed task ownership", selected)
	}
	if err := f.app.Cancel(task.ID); err != nil {
		t.Fatal(err)
	}
	waitNativeTask(t, deadline(t), f.app, task.ID, cursor)
	batch, err := f.app.Replay(cursor)
	if err != nil || batch.Snapshot != nil {
		t.Fatal(err)
	}
	seen := false
	for _, event := range batch.Events {
		if event.Task == task.ID {
			seen = true
			if event.Session != task.Session {
				t.Fatal("task event used foreground session", event)
			}
		}
	}
	if !seen {
		t.Fatal("task events lost after selection changed")
	}
}

func TestSnapshotSeparatesExecutingConversation(t *testing.T) {
	f := newFixture(t, modeltest.Generator(func(ctx context.Context, _ model.Request, _ func(model.Event) error) error {
		<-ctx.Done()
		return ctx.Err()
	}))
	task, _ := startNativeTask(t, f, "snapshot-execution", "wait")
	selected, err := f.app.Select(deadline(t), "", true)
	if err != nil {
		t.Fatal(err)
	}
	wire := tlsWire(t, "grpc", f.api)
	state := call(t, deadline(t), wire, &v1.Command{Operation: &v1.Command_State{State: &v1.StateRequest{}}}).GetState()
	if state.GetSession().GetId() != selected.Session.ID || state.GetExecution().GetSession().GetId() != task.Session || state.GetExecution().GetTaskId() != task.ID || len(state.Tasks) != 1 {
		t.Fatal("snapshot mixed selection and execution", state)
	}
}
