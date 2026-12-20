// Purpose: Keep command metadata reads from blocking peer registration and removal.
// Pattern: Deterministic concurrent source-lifetime regression test.
// Usage: Service snapshots source ownership before calling close-safe metadata readers.
// Related: internal/commands/teamrequest/activity.go, internal/commands/teamrequest/service.go.
package teamrequest

import (
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config/credentials"
)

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
