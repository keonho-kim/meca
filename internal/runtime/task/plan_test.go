// Purpose: Verify restart across an interrupted dependency chain and committed early delivery.
// Pattern: Reopen an ordinary conversation through the public session API.
// Usage: go test ./internal/runtime/task.
// Related: internal/storage/sqlite/task_plan.go, internal/agent/channel/delivery.go.
package task_test

import (
	"testing"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/runtime/task"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

func TestRestartWithPendingWork(t *testing.T) {
	ctx, project := t.Context(), t.TempDir()
	sessions, err := sqlite.OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := sessions.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	root := db.Session().ID
	tasks := []work.Task{
		{Mode: "team", Objective: "Decide the interface", Members: 3},
		{Mode: "single", Objective: "Integrate", Predecessor: 1},
		{Mode: "single", Objective: "Draft examples", Predecessor: 1, AfterReport: true},
	}
	if err = db.Plan(ctx, tasks); err != nil {
		t.Fatal(err)
	}
	child, lease, gen, err := db.OpenSwarmChild(ctx, tasks[0])
	if err != nil {
		t.Fatal(err)
	}
	id := child.Session().ID
	if _, err = db.Send(ctx, board.Post{Actor: board.Actor{Branch: id, Session: id, Space: "Swarm", Name: "Ren"}, Tool: "channel", Key: "early", Body: "GET /", Title: "interface"}, []string{"task/3"}, false); err != nil {
		t.Fatal(err)
	}
	if err = db.FinishSwarmChild(ctx, id, gen, "suspended", nil); err != nil {
		t.Fatal(err)
	}
	child.Close()
	lease.Close()
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sessions.Open(ctx, project, root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	chain, err := task.Recover(ctx, db, tasks[1].ID)
	if err != nil || len(chain) != 2 || chain[0].Session != id || chain[0].Members != 3 || chain[1].Session != "" || chain[1].Objective != "Integrate" {
		t.Fatalf("%+v %v", chain, err)
	}
	early, err := task.Recover(ctx, db, tasks[2].ID)
	if err != nil || len(early) != 1 || early[0].Objective != "Draft examples" {
		t.Fatalf("%+v %v", early, err)
	}
	child, lease, gen, err = db.OpenSwarmChild(ctx, chain[0])
	if err != nil {
		t.Fatal(err)
	}

	if err = db.FinishSwarmChild(ctx, id, gen, "completed", nil); err != nil {
		t.Fatal(err)
	}
	child.Close()
	lease.Close()
	stale := tasks[0]
	stale.Session = id
	if child2, l2, _, e := db.OpenSwarmChild(ctx, stale); e == nil {
		child2.Close()
		l2.Close()
		t.Fatal("stale attempt reopened completed work")
	}
	chain, err = task.Recover(ctx, db, tasks[1].ID)
	if err != nil || len(chain) != 1 || chain[0].Objective != "Integrate" {
		t.Fatalf("replayed completed dependency %+v %v", chain, err)
	}
}
