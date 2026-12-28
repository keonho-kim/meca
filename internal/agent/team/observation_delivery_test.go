// Purpose: Preserve shared facts without waking peers for passive status or retaining completed commands.
// Pattern: Deterministic room and command-lifecycle regression tests.
// Usage: Team tests cover notification, admission and terminal metadata ownership together.
// Related: internal/agent/team/observations.go, internal/agent/team/inbox.go.
package team

import (
	"context"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/channel"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestPassiveCommandFactsReachPeersWithoutRequestingInference(t *testing.T) {
	r := testRoom(t)
	p, other := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	op := &toolapi.Operation{Name: "execute_command", Status: "tool_succeeded", Command: "cat README.md", Process: &toolapi.ProcessOutcome{CommandID: "one", Status: "exited"}}
	ref := &runrecord.EventReference{Session: "session_private", Sequence: 1, Shared: "b42"}
	if err := p.Emit(runrecord.Event{Kind: "tool_succeeded", Operation: op, Reference: ref}); err != nil {
		t.Fatal(err)
	}
	if len(r.active[other.ID].wake) != 0 {
		t.Fatal("a successful inspection woke an idle teammate")
	}
	if r.active[other.ID].attention != 0 {
		t.Fatal("passive status requested another model call")
	}
	batch, err := other.Inbox(r.ctx)
	facts := other.ContextObservations(nil).Text
	if err != nil || len(batch.Messages) != 0 || batch.Cursor == 0 || !strings.Contains(facts, op.Command) {
		t.Fatal("the next decision lost the passive observation", batch, err)
	}
	if !strings.Contains(facts, ref.Shared) || strings.Contains(facts, ref.Session) {
		t.Fatal("expected only the shared reference in peer context")
	}
	op = &toolapi.Operation{Name: "write_file", Status: "tool_succeeded", Changes: []toolapi.FileChange{{Path: "/project/api.go", Action: "modified"}}}
	if err := p.Emit(runrecord.Event{Kind: "tool_succeeded", Operation: op}); err != nil {
		t.Fatal(err)
	}
	batch, err = other.Inbox(r.ctx)
	if err != nil || len(batch.Messages) != 1 || len(r.active[other.ID].wake) != 1 {
		t.Fatal("actual changes stopped notifying teammates", batch, err)
	}
}

type checkedObservationStore struct {
	*memoryRoom
	referenced bool
}

func (s *checkedObservationStore) AppendTeamMessage(ctx context.Context, message channel.Message) (channel.Message, error) {
	if err := ctx.Err(); err != nil {
		return channel.Message{}, err
	}
	s.referenced = message.Reference != nil
	return s.memoryRoom.AppendTeamMessage(ctx, message)
}

func TestCommittedResultKeepsItsGroupedReferenceAfterCancellation(t *testing.T) {
	r := testRoom(t)
	store := &checkedObservationStore{memoryRoom: r.options.Store.(*memoryRoom)}
	r.options.Store = store
	separateWrites := 0
	r.options.Record = func(context.Context, runrecord.Event) error { separateWrites++; return nil }
	r.cancel(context.Canceled)
	p := &Peer{ID: "Hana", room: r}
	event := runrecord.Event{Kind: "tool_succeeded", Reference: &runrecord.EventReference{Session: "session_private", Sequence: 1},
		Operation: &toolapi.Operation{Name: "write_file", Status: "tool_succeeded", Changes: []toolapi.FileChange{{Path: "/project/api.go", Action: "modified"}}}}
	if err := p.Emit(event); err != nil || !store.referenced || separateWrites != 0 {
		t.Fatal("committed result lost its reference or wrote it separately", store.referenced, separateWrites, err)
	}
}

func TestCommandFailureAndCancellationStillWakeTeammates(t *testing.T) {
	for _, terminal := range []struct {
		name, status, outcome string
		exit                  int
	}{
		{"nonzero", "exited", "tool_succeeded", 1},
		{"cancelled", "cancelled", "tool_succeeded", 0},
		{"failed", "exited", "tool_failed", 0},
	} {
		t.Run(terminal.name, func(t *testing.T) {
			r := testRoom(t)
			p := &Peer{ID: "Hana", room: r}
			op := &toolapi.Operation{Name: "execute_command", Status: terminal.outcome, Command: "run failed check",
				Process: &toolapi.ProcessOutcome{CommandID: "one", Status: terminal.status, ExitCode: terminal.exit}}
			if err := p.Emit(runrecord.Event{Kind: terminal.outcome, Operation: op}); err != nil {
				t.Fatal(err)
			}
			if len(r.active["Ren"].wake) != 1 {
				t.Fatal("a failure or cancellation was treated as passive status")
			}
			other := &Peer{ID: "Ren", room: r}
			batch, err := other.Inbox(r.ctx)
			if err != nil || len(batch.Messages) == 0 || strings.Contains(other.ContextObservations(nil).Text, "run failed check") {
				t.Fatal("command failure should reach peers only through their inbox", err)
			}
		})
	}
}

func TestCommandPollingPublishesOnlyStateChanges(t *testing.T) {
	r := testRoom(t)
	p := &Peer{ID: "Hana", room: r}
	for _, step := range []struct{ name, status string }{
		{"execute_command", "running"}, {"wait_command", "running"},
		{"wait_command", "exited"}, {"wait_command", "exited"},
	} {
		op := &toolapi.Operation{Name: step.name, Status: "tool_succeeded", Process: &toolapi.ProcessOutcome{CommandID: "background", Status: step.status}}
		if err := p.Emit(runrecord.Event{Kind: "tool_succeeded", Operation: op}); err != nil {
			t.Fatal(err)
		}
	}
	messages, _, err := p.ReadMessages(r.ctx, 0)
	if err != nil || len(messages) != 2 {
		t.Fatal("command polling rebroadcast a status", len(messages), err)
	}
}
