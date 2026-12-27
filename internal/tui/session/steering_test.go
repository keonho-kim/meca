// Purpose: Verify local commands and draft recovery during steering.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tui/session.
// Related: internal/tui/session/commands.go, internal/tui/session/steering.go, internal/tui/composer/queue/recovery.go.
package session

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
	"github.com/keonho-kim/meca/internal/tui/input"
)

func TestSteeringKeepsLocalCommands(t *testing.T) {
	a := fixture(t)
	a.work.state = workerAgent
	a.compose.steering = make(chan requestinput.Request, 1)
	a.compose.editor.Set("Use the alternate approach")
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	select {
	case text := <-a.compose.steering:
		if text.Text != "Use the alternate approach" {
			t.Fatal(text)
		}
	default:
		t.Fatal("message was not queued")
	}
	if a.compose.editor.String() != "" || len(a.compose.steeringDrafts) != 1 {
		t.Fatal("queued draft was lost")
	}
	a.compose.editor.Set("!dir")
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	if a.page != "files" && !a.files.directoryLoading {
		t.Fatal("local command was swallowed by steering")
	}
}

func TestOversizedSteeringRestoresSeparateRequests(t *testing.T) {
	a := screenFixture(t)
	a.compose.steering = make(chan requestinput.Request, 16)
	body := strings.Repeat("x", 9<<20)
	a.steerInput(body)
	a.steerInput(body)
	a.restoreSteering()
	if len(a.compose.editor.String()) > input.MaxBytes || len(a.compose.queued.Messages) != 2 {
		t.Fatal("steering recovery merged or lost accepted messages")
	}
	if !a.compose.queued.Paused {
		t.Fatal("oversized recovery did not pause automatic dispatch")
	}
	a.compose.editor.Set("current draft")
	a.finishPending(true)
	if len(a.compose.queued.Messages) != 2 || a.compose.editor.String() != "current draft" || a.work.state.active() {
		t.Fatal("another completion automatically dispatched recovered input")
	}
}

func TestSwarmSteeringShowsPendingThenOneCommittedMessage(t *testing.T) {
	a := screenFixture(t)
	a.team.mode = work.Swarm
	a.work.state = workerAgent
	a.compose.steering = make(chan requestinput.Request, 2)
	a.chat.output.Follow = true
	a.steerInput("Switch version")
	a.render()
	if !strings.Contains(strings.Join(screenRows(a, 24), " "), "Switch version") {
		t.Fatal(screenRows(a, 24))
	}
	a.receiveRuntime(&record.Event{Kind: "user_message", Text: "Switch version"})
	a.receiveRuntime(&record.Event{Kind: "progress", Text: "Updated version"})
	a.render()
	got := strings.Join(screenRows(a, 24), " ")
	if strings.Count(got, "Switch version") != 1 || strings.Index(got, "Updated version") < strings.Index(got, "Switch version") {
		t.Fatal(got)
	}
}
