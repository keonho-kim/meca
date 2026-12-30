// Purpose: Verify failure and shutdown respect queued-editor ownership.
// Pattern: Event-loop lifecycle contract tests.
// Usage: go test ./internal/tui/session -run 'TestPendingEditFailure|TestPendingEditExit'.
// Related: internal/tui/session/pending_edit.go, internal/tui/session/steering.go, internal/tui/session/app.go.
package session

import (
	"context"
	"testing"

	"github.com/gdamore/tcell/v3"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func TestPendingEditFailurePreservesChangesAndUndeliveredSteering(t *testing.T) {
	for _, save := range []bool{false, true} {
		a := screenFixture(t)
		a.work.state = workerAgent
		a.compose.queued.Messages = queuedRequests("first", "second")
		a.compose.steeringDrafts = queuedRequests("undelivered direction")
		a.compose.editor.Set("unsent draft")
		pendingArrow(a, tcell.KeyLeft)
		a.runes(" revised")
		a.receive(notice{Done: true, Err: context.DeadlineExceeded})
		if a.work.state.active() || a.compose.queued.Edit == nil || a.compose.editor.String() != "second revised" || len(a.compose.steeringDrafts) != 0 {
			t.Fatal("failure overwrote queued editing with the normal input draft")
		}
		key, second := tcell.KeyEscape, "second"
		if save {
			key, second = tcell.KeyEnter, "second revised"
		}
		a.keyEvent(tcell.NewEventKey(key, "", 0))
		want := "first\n\n" + second + "\n\nundelivered direction\n\nunsent draft"
		if a.work.state.active() || a.compose.queued.Edit != nil || a.compose.queued.Messages != nil || a.compose.editor.String() != want {
			t.Fatalf("failed task resumed or lost input: %q; want %q", a.compose.editor.String(), want)
		}
	}
}

func TestPendingEditExitDoesNotResumeDeferredDispatch(t *testing.T) {
	a := screenFixture(t)
	a.work.state = workerAgent
	a.compose.queued.Messages = queuedRequests("queued")
	a.compose.editor.Set("unsent draft")
	pendingArrow(a, tcell.KeyLeft)
	a.receive(notice{Done: true, RunStatus: runrecord.Answered})
	a.requestExit()
	if !a.exit || a.work.state.active() || a.compose.queued.Edit != nil || a.compose.queued.Messages != nil || a.compose.editor.String() != "queued\n\nunsent draft" {
		t.Fatal("shutdown started another request or retained queued editing")
	}
}
