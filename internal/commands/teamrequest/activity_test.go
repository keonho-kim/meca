// Purpose: Keep command metadata reads from blocking peer registration and removal.
// Pattern: Deterministic concurrent source-lifetime regression test.
// Usage: Service snapshots source ownership before calling close-safe metadata readers.
// Related: internal/commands/teamrequest/activity.go, internal/commands/teamrequest/service.go.
package teamrequest

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/channel"
	projection "github.com/keonho-kim/meca/internal/agent/context"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/policy"
)

func TestSparseAssignmentDirectionsKeepOrderAndScope(t *testing.T) {
	c := &coordinator{service: &Service{}, jobs: make(map[int]*job)}
	c.base.Board = &channel.Client{Group: &channel.Group{}}
	// A recovered chain may include more queued rows than can execute at once.
	for i := range config.MaxSwarmConcurrency + 1 {
		id := 17 + 13*i
		c.activeIDs = append(c.activeIDs, id)
		c.jobs[id] = &job{row: i}
		c.service.assignments = append(c.service.assignments, work.Assignment{ID: work.TaskKey(id), Mode: "team", Status: "running"})
	}
	child := *c.base.Board
	child.Task = 30
	peer, err := child.Join(t.Context(), "s", "Mina")
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	var updated []string
	c.base.AssignmentsChanged = func(update work.AssignmentUpdate) {
		for _, row := range update.Rows {
			updated = append(updated, row.ID)
		}
	}
	last := c.activeIDs[len(c.activeIDs)-1]
	c.sent("parent", []string{strconv.Itoa(last), "Mina", "30", "Mina"}, "directed\nprivate")
	if !slices.Equal(updated, []string{work.TaskKey(30), work.TaskKey(last)}) || c.service.assignments[1].Notify != "Mina" {
		t.Fatal("targets lost task order, first address or uniqueness", updated)
	}
	c.sent("parent", []string{"Mina", "all"}, "broadcast")
	for i, row := range c.service.assignments {
		if row.Progress != "broadcast" || (i != 1 && row.Notify != "all") || (i == 1 && row.Notify != "Mina") {
			t.Fatalf("incorrect target at slot %d: %+v", i, row)
		}
	}
	if text := c.observations(nil); !strings.Contains(text, "#30 team Mina running") || strings.Contains(text, "broadcast") {
		t.Fatal("observation leaked a direction or lost a member", text)
	}
}

type waitingCommandSource struct{ entered, release chan struct{} }

func (s waitingCommandSource) CommandActivity() []toolapi.CommandRun {
	close(s.entered)
	<-s.release
	return []toolapi.CommandRun{{ID: "command", Status: "running"}}
}

func TestCommandSourceReadDoesNotHoldRegistryLock(t *testing.T) {
	source := waitingCommandSource{entered: make(chan struct{}), release: make(chan struct{})}
	service := &Service{}
	service.track("Hana", source)
	done := make(chan struct{})
	go func() { service.CommandActivity(); close(done) }()
	<-source.entered
	removed := make(chan struct{})
	go func() { service.track("Hana", nil); close(removed) }()
	select {
	case <-removed:
	case <-time.After(5 * time.Second):
		close(source.release)
		<-done
		t.Fatal("metadata reader retained the service registry lock")
	}
	close(source.release)
	<-done
	if service.active != nil {
		t.Fatal("removed source remained registered")
	}
}

func TestTeamActivityAndRecovery(t *testing.T) {
	s := &Service{assignments: []work.Assignment{{Status: "running"}}}
	c := &coordinator{service: s}
	c.base.Vault = &credentials.Vault{}
	live := childActivity{owner: c}
	live.observe(record.Event{Kind: "model_activity", Agent: "A", Activity: &record.ModelActivity{ReceivedBytes: 2048}})
	live.observe(record.Event{Kind: "tool_started", Agent: "B", Call: &toolapi.Call{Name: "wait"}})
	if row := s.Assignments()[0]; row.Phase != "receiving" || row.Tool != "2.0 KiB" {
		t.Fatal(row)
	}
	c.checkSilence(time.Now().Add(time.Minute))
	if s.Assignments()[0].Phase != "quiet" {
		t.Fatal("quiet stream presented as active")
	}
	live.observe(record.Event{Kind: "model_activity", Agent: "A", Activity: &record.ModelActivity{ReceivedBytes: 4096}})
	if s.Assignments()[0].Phase != "receiving" {
		t.Fatal("stream did not resume")
	}
	live.observe(record.Event{Kind: "team_message", Agent: "A", Text: "Done"})
	if row := s.Assignments()[0]; row.Tool != "wait" {
		t.Fatal(row)
	}

	live.observe(record.Event{Kind: "tool_started", Agent: "B", Call: &toolapi.Call{Name: "wait_command"}})
	c.checkSilence(time.Now().Add(time.Minute))
	if row := s.Assignments()[0]; row.Phase != "tool" || row.Tool != "wait_command" {
		t.Fatal(row)
	}
	r := report{Status: "completed"}
	for _, exit := range []int{1, 0} {
		r.observe(record.Event{Kind: "tool_succeeded", Call: &toolapi.Call{Name: "execute_command"}, Operation: &toolapi.Operation{Process: &toolapi.ProcessOutcome{Status: "exited", ExitCode: exit}}}, c)
	}
	if r.Issues == nil || r.Issues.CommandExits != 1 || r.Issues.Last != "command exited 1" || r.Failure != nil {
		t.Fatal(r.Issues)
	}
}

func TestSwarmSteeringPreservesCompletedReportsAndOnlyLiveActivity(t *testing.T) {
	c := &coordinator{
		service:   &Service{assignments: []work.Assignment{{Mode: "team", Status: "running"}}},
		activeIDs: []int{2},
		jobs:      map[int]*job{2: {mode: "team", handoff: handoff{task: 2, status: "running"}}},
	}
	c.base.Board = &channel.Client{Group: &channel.Group{}}
	wake := make(chan struct{}, 1)
	c.base.SteeringReady = wake
	first := report{Task: 1, Mode: "single", Status: "completed", Report: "Checked \"line 1\"\nwith quotes."}
	c.completed = []report{first}
	wake <- struct{}{}
	body, err := c.Await(t.Context())
	var reports []report
	if err != nil || json.Unmarshal([]byte(body), &reports) != nil || len(reports) != 1 || reports[0].Report != first.Report {
		t.Fatal("a steering event must only persist completed reports", body, err)
	}
	req, err := projection.Build(projection.Input{
		Messages:     []model.Message{{Role: "system", ToolName: "swarm", Content: body}},
		Observations: model.WorkView{Text: c.observations(nil)},
		MaxBytes:     4096,
		Redact:       func(s string) string { return s },
	})
	if err != nil || len(req.Messages) != 3 || req.Messages[1].Role != "user" || !strings.Contains(req.Messages[1].Content, body) || !strings.Contains(req.Messages[2].Content, "running") {
		t.Fatal("lost report, safe JSON quoting or remaining live task", err)
	}
	wake <- struct{}{}
	if body, err = c.Await(t.Context()); err != nil || body != "" {
		t.Fatal("empty wake replayed task information", body, err)
	}
	wake <- struct{}{}
	next, err := c.collect(t.Context(), -1, true)
	if err != nil || json.Unmarshal(next.Content, &reports) != nil || len(reports) != 1 || reports[0].Task != 2 || reports[0].Status != "running" {
		t.Fatal("explicit wait lost live assignments", err)
	}
}

func TestDirectedReportsAcrossASecondBatch(t *testing.T) {
	c := &coordinator{service: &Service{}, maxID: 17}
	c.base.Board = &channel.Client{Group: &channel.Group{}}
	c.base.Vault = &credentials.Vault{}
	c.base.Config.SwarmConcurrency = 2
	c.service.Spawn = func(context.Context, work.Task) (Worker, error) { t.Fatal("unexpected launch"); return Worker{}, nil }
	if err := c.base.Vault.Remember("private-fixture-secret"); err != nil {
		t.Fatal(err)
	}
	op, err := c.Prepare(t.Context(), policy.System, toolapi.Call{Name: "delegate", Arguments: json.RawMessage(`{"contract":"id: private-fixture-secret","tasks":[{"objective":"provide data"},{"objective":"private client task"}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	op.(*batch).publishBatch()
	body, err := c.service.childInput(t.Context(), *c.jobs[18].queued, "", nil)
	rows := c.snapshot(18)
	if len(rows) != 1 || !slices.Equal(rows[0].Batch, []int{18, 19}) {
		t.Fatal("missing report addresses", rows)
	}
	if err != nil || strings.Contains(body, "private client task") || !strings.Contains(body, "id: [redacted]") || strings.Contains(body, "private-fixture-secret") {
		t.Fatal(body, err)
	}
}
