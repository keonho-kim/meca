// Purpose: Verify restart across an interrupted dependency chain and committed early delivery.
// Pattern: Reopen an ordinary conversation through the public session API.
// Usage: go test ./internal/runtime/task.
// Related: internal/storage/sqlite/task_plan.go, internal/agent/channel/delivery.go.
package task_test

import (
	"strconv"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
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
	const contract = "interface v1"
	if err = db.Plan(ctx, tasks, contract); err != nil {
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
	if err != nil || len(chain) != 2 || chain[0].Session != id || chain[0].Members != 3 || chain[1].Session != "" || chain[1].Objective != "Integrate" || chain[0].Contract != contract || chain[1].Contract != contract {
		t.Fatalf("%+v %v", chain, err)
	}
	early, err := task.Recover(ctx, db, tasks[2].ID)
	if err != nil || len(early) != 1 || early[0].Objective != "Draft examples" || early[0].Contract != contract {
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

func TestStoppedDependencyDoesNotReturnAsQueued(t *testing.T) {
	ctx, project := t.Context(), t.TempDir()
	sessions, err := sqlite.OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := sessions.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	batch := []work.Task{{Objective: "A"}, {Objective: "B", Predecessor: 1}, {Objective: "C", Predecessor: 2}, {Objective: "D"}}
	if err = db.Plan(ctx, batch, ""); err != nil {
		t.Fatal(err)
	}
	if cancelled, err := db.CancelTask(ctx, batch[0].ID); err != nil || !cancelled {
		t.Fatal(err)
	}
	rest, err := db.SuspendedTasks(ctx)
	if err != nil || len(rest) != 1 || rest[0].Objective != "D" {
		t.Fatalf("unreachable tasks offered on restart: %v %v", rest, err)
	}
}

func TestRecoverAnswerBeforeParentSettlement(t *testing.T) {
	ctx, project := t.Context(), t.TempDir()
	sessions, err := sqlite.OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := sessions.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tasks := []work.Task{{Mode: "single", Objective: "Compile", Directory: project, Shared: true}, {Objective: "Check", Predecessor: 1}}
	if err = db.Plan(ctx, tasks, ""); err != nil {
		t.Fatal(err)
	}
	if err = db.AmendTask(ctx, tasks[1].ID, 0, "Check the revised API"); err != nil {
		t.Fatal(err)
	}
	child, lease, _, err := db.OpenSwarmChild(ctx, tasks[0])
	if err != nil {
		t.Fatal(err)
	}
	id := child.Session().ID
	post := board.Post{Actor: board.Actor{Space: "Swarm", Session: id, Branch: id, Name: "Ren"}, Tool: "report", Key: "final", Title: "Compile"}
	var ref record.MessageReference
	if err = child.Commit(ctx, id, []record.Entry{{Message: &model.Message{Role: "assistant", Content: "Complete"}, MessageReceipt: &ref, Board: &post}}); err != nil {
		t.Fatal(err)
	}
	if stopped, err := db.CancelTask(ctx, tasks[0].ID); err != nil || stopped {
		t.Fatal("late stop discarded a committed report or its waiting consumer", err)
	}
	// Simulate process loss between durable final output and parent settlement.
	child.Close()
	lease.Close()
	available, err := db.SuspendedTasks(ctx)
	if err != nil || len(available) != 2 || available[0].Report == 0 {
		t.Fatal(available, err)
	}
	done, err := db.LoadTask(ctx, tasks[0].ID)
	if err != nil || done.State != "completed" || !done.Shared {
		t.Fatal(done, err)
	}
	rest, err := task.Recover(ctx, db, tasks[1].ID)
	if err != nil || len(rest) != 1 || rest[0].Objective != "Check the revised API" {
		t.Fatal(rest, err)
	}
	again, err := db.SuspendedTasks(ctx)
	if err != nil || len(again) != 1 || again[0].ID != tasks[1].ID {
		t.Fatal("duplicate recovery", again, err)
	}
	// Re-entering a completed producer must not strand an old consumer
	// or replace the report that originally satisfied its prerequisite.
	for _, invalid := range []string{" ", done.Objective} {
		if err := db.AmendTask(ctx, done.ID, done.Attempt, invalid); err == nil {
			t.Fatal("completed work repeated")
		}
	}
	if err := db.AmendTask(ctx, done.ID, done.Attempt, "Follow up"); err != nil {
		t.Fatal(err)
	}
	owner := db.Session().ID
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := sessions.Open(ctx, project, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	pending, err := reopened.LoadTask(ctx, done.ID)
	if err != nil || pending.State != work.Suspended || pending.Session != done.Session || pending.Objective != "Follow up" || pending.Report != 0 {
		t.Fatal("follow-up lost", pending, err)
	}
	if stale, lease, _, err := reopened.OpenSwarmChild(ctx, done); err == nil {
		stale.Close()
		lease.Close()
		t.Fatal("stale direction admitted")
	}
	if cancelled, err := reopened.CancelTask(ctx, done.ID); err != nil || !cancelled {
		t.Fatal(cancelled, err)
	}
	prior, err := task.Recover(ctx, reopened, tasks[1].ID)
	if err != nil || len(prior) != 1 || len(prior[0].Share) != 1 || prior[0].Share[0] != board.RefPrefix+strconv.FormatInt(done.Report, 10) {
		t.Fatal("consumer lost original result", prior, err)
	}
}

func TestInterfaceAndDirectedReportsReachOnlyAssignedPeers(t *testing.T) {
	ctx, root := t.Context(), t.TempDir()
	sessions, err := sqlite.OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := sessions.Create(ctx, root, root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tasks := []work.Task{{Objective: "producer"}, {Objective: "consumer", Mode: "team", Members: 2}}
	if err = db.Plan(ctx, tasks, "interface v1"); err != nil {
		t.Fatal(err)
	}
	group := &channel.Group{}
	team := channel.Client{Store: db, Group: group, Actor: board.Actor{Space: "Swarm", Task: tasks[1].ID, Branch: "consumer"}}
	group.Queue(team.Task)
	producer := channel.Client{Store: db, Group: group, Actor: board.Actor{Space: "Swarm", Task: tasks[0].ID, Branch: "producer", Session: "producer", Name: "Ren"}}
	join := func(name string) *channel.Client {
		peer, err := team.Join(ctx, name, name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(peer.Close)
		return peer
	}
	first := join("Aiko")
	if receipt, err := producer.Share(ctx, "agreement", "field user_id", team.Task); err != nil || receipt.Count != 1 {
		t.Fatal(receipt, err)
	}
	if _, err := producer.Send(ctx, "bad", []string{first.Name}, "change direction"); err == nil {
		t.Fatal("sibling steered peer")
	}
	second := join("Avery")
	for _, peer := range []*channel.Client{first, second} {
		delivery, err := db.NextDelivery(ctx, peer.Session, 0)
		if err != nil || delivery.Text != "field user_id" || delivery.Urgent {
			t.Fatal(delivery, err)
		}
		page, err := db.BoardPage(ctx, peer.Actor, board.Query{Text: "interface v1"}, 0)
		if err != nil || len(page.Items) != 1 {
			t.Fatal(page, err)
		}
	}
	outsider := board.Actor{Space: "Swarm", Task: 3, Branch: "other", Session: "other"}
	if page, err := db.BoardPage(ctx, outsider, board.Query{}, 0); err != nil || len(page.Items) != 0 {
		t.Fatal("cross-task leak", page, err)
	}
}
