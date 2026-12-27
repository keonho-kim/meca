// Purpose: Keep live activity, scoped directions and completed answers separate.
// Pattern: Request-scoped activity and delivery scenarios.
// Usage: Run go test ./internal/commands/teamrequest.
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
	if text := c.observations(nil); !strings.Contains(text, "Mina") || strings.Contains(text, "broadcast") {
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
	if len(service.CommandActivity()) != 0 {
		t.Fatal("removed source remained registered")
	}
}

func TestTeamActivityAndRecovery(t *testing.T) {
	s := &Service{assignments: []work.Assignment{{Status: "running"}}}
	c := &coordinator{service: s}
	c.base.Vault = &credentials.Vault{}
	live := childActivity{owner: c}
	live.observe(record.Event{Kind: "team_discussion", Agent: "Ren", Text: "Use version 2", Team: &record.TeamNote{ReplyAuthor: "Hana", Mentions: []string{"Hana", "Joe"}}})
	live.observe(record.Event{Kind: "tool_started", Agent: "B", Text: "Reading main.go", Call: &toolapi.Call{Name: "read_file"}})
	if got := s.Assignments()[0].ActivityText(); got != "Ren → @Hana, @Joe · Use version 2" {
		t.Fatal(got)
	}
	live.observe(record.Event{Kind: "model_activity", Agent: "A", Activity: &record.ModelActivity{ReceivedBytes: 2048}})
	live.observe(record.Event{Kind: "tool_started", Agent: "B", Call: &toolapi.Call{Name: "wait"}})
	if row := s.Assignments()[0]; row.Phase != "receiving" || row.Tool == "" {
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
	first.Paths, first.Received = []string{"private.txt"}, map[string]string{"peer": "b1"}
	c.completed = []report{first}
	wake <- struct{}{}
	body, err := c.Await(t.Context())
	var reports []report
	if err != nil || json.Unmarshal([]byte(body), &reports) != nil || len(reports) != 1 || reports[0].Report != first.Report {
		t.Fatal("a steering event must only persist completed reports", body, err)
	}
	if strings.Contains(body, "private.txt") || strings.Contains(body, "b1") || strings.Contains(body, "running") {
		t.Fatal("private activity leaked into the completed report", body)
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
	body, err := c.service.childInput(t.Context(), *c.jobs[18].queued, "", "")
	rows := c.snapshot(18)
	if len(rows) != 1 || !slices.Equal(rows[0].Batch, []int{18, 19}) {
		t.Fatal("missing report addresses", rows)
	}
	if err != nil || strings.Contains(body, "private client task") || !strings.Contains(body, "id: [redacted]") || strings.Contains(body, "private-fixture-secret") {
		t.Fatal(body, err)
	}
}

func TestHandoffKeepsDistinctRequirementsAndAttributedEvidence(t *testing.T) {
	s := &Service{}
	task := assignment{id: 3, contract: "Use the EUR price.", Objective: "Use the EUR price.",
		inputs: []handoff{
			{task: 1, objective: "Use the EUR price.", status: "completed", text: "Source verified."},
			{task: 2, objective: "Use the EUR price. Round up.", status: "completed", text: "Round up."},
		}}
	body, err := s.childInput(t.Context(), task, "", "")
	if err != nil || strings.Count(body, "Use the EUR price.") != 2 ||
		!strings.Contains(body, task.inputs[1].objective) || !strings.Contains(body, "Source verified.") ||
		strings.Count(body, "Round up.") != 2 {
		t.Fatal("handoff repeated identical instructions or removed distinct evidence", body, err)
	}
}
