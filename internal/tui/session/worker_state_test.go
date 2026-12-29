// Purpose: Verify worker cancellation, late results and error delivery.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tui/session.
// Related: internal/tui/session/worker_state.go, internal/tui/session/activity.go, internal/tui/session/worker_result.go.
package session

import (
	"errors"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestWorkerStateCancellation(t *testing.T) {
	for _, initial := range []workerState{workerIdle, workerAgent, workerSetup} {
		state := initial
		state.stop()
		state.stop()
		if state.active() != initial.active() || state.agent() != initial.agent() || state.stopping() != initial.active() {
			t.Fatalf("invalid cancellation transition: %v -> %v", initial, state)
		}
	}
	a := screenFixture(t)
	a.work.state = workerAgent
	a.receiveRuntime(&runrecord.Event{Kind: "compaction_started"})
	a.work.state.stop()
	a.resetIndicators()
	a.receiveRuntime(&runrecord.Event{Kind: "compaction_started"})
	if a.work.indicatorTimer != nil || a.work.indicatorTicks != nil {
		t.Fatal("late phase event restarted a cancelled timer")
	}
}

func TestWorkerErrorDisplayedOnce(t *testing.T) {
	for _, page := range []string{"chat", "model"} {
		t.Run(page, func(t *testing.T) {
			a := screenFixture(t)
			a.page, a.work.state = page, workerSetup
			a.receive(notice{Done: true, Err: errors.New("Connection diagnostic failed")})
			check := func() {
				t.Helper()
				a.render()
				var rows strings.Builder
				for row := 0; row < 24; row++ {
					rows.WriteString(screenLine(a.screen, row, 80))
				}
				if count := strings.Count(rows.String(), "Connection diagnostic failed"); count != 1 {
					t.Fatalf("error displayed %d times", count)
				}
			}
			check()
			if page != "chat" {
				a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
			}
			check()
		})
	}
}

func TestCancelledSetupDiscardsSuccessfulLateResult(t *testing.T) {
	a := screenFixture(t)
	a.work.state = workerSetup
	a.connection.setupRevision = 2
	a.connection.selection.Model = "current"
	cancelled := false
	a.work.cancel = func() { cancelled = true }
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if !cancelled {
		t.Fatal("connection not cancelled")
	}
	a.receive(notice{SetupRevision: 2, Done: true, Models: []string{"late"}, Selection: &connection.Selection{}})
	if a.work.state.active() || a.page != "chat" || a.connection.selection.Model != "current" || a.connection.modelForm != nil {
		t.Fatal("late result changed cancelled screen")
	}
	a.work.state = workerSetup
	a.connection.setupRevision = 3
	a.receive(notice{SetupRevision: 2, Done: true, Models: []string{"old"}})
	if !a.work.state.active() || a.page != "chat" {
		t.Fatal("old completion stopped newer request")
	}
}
