// Purpose: Verify Swarm activity, attribution and assignment navigation.
// Pattern: Virtual terminal behavior tests.
// Usage: go test ./internal/tui/session -run TestSwarm.
// Related: internal/tui/view/swarm.go, internal/tui/view/swarm_detail.go.
package session

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func TestSwarmInspectAssignmentAcrossCompletion(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.screen.SetSize(88, 30)
	a.team.mode = work.Swarm
	a.team.hud = view.NewSwarmHUD([]work.Assignment{{
		ID: "task/123", Revision: 1, Mode: "single", Status: "running", Author: "Ren", Notify: "parent", Progress: "Ready", Title: "**Review**\n\n- Check routes",
	}})
	a.compose.editor.Set("next request")
	a.render()
	if text := strings.Join(screenRows(a, 9), "\n"); strings.Contains(text, "**") || !strings.Contains(text, "#123") || strings.Count(text, "Review") != 1 || !strings.Contains(text, "Ren → @parent") {
		t.Fatal(text)
	}
	click := func(label string) {
		t.Helper()
		for y, row := range screenRows(a, 30) {
			if strings.Contains(row, label) {
				a.mouse(tcell.NewEventMouse(3, y, tcell.Button1, 0))
				a.mouse(tcell.NewEventMouse(3, y, tcell.ButtonNone, 0))
				a.render()
				return
			}
		}
		t.Fatalf("missing %q on the Swarm board", label)
	}
	screen := &clipboardScreen{Screen: a.screen}
	a.screen = screen
	for y, row := range screenRows(a, 30) {
		if strings.Contains(row, "Review") {
			drag(a, 0, y, 86, y)
			break
		}
	}
	if !strings.Contains(screen.copied, "Review") || a.team.hud.BoardFocused() {
		t.Fatal("drag opened assignment instead of copying the row")
	}
	a.press(tcell.KeyEscape)
	click("Review")
	a.press(tcell.KeyF2)
	a.render()
	if a.team.hud.BoardFocused() || a.activity().Swarm || strings.Contains(strings.Join(screenRows(a, 30), "\n"), "Check routes") {
		t.Fatal("hidden board retained focus or content")
	}
	a.team.hud.Apply(work.AssignmentUpdate{Rows: []work.Assignment{{
		ID: "task/123", Revision: 2, Mode: "single", Status: "completed",
	}}})
	a.press(tcell.KeyF3)
	a.render()
	if !a.team.hud.BoardFocused() {
		t.Fatal("board did not resume inspection")
	}
	if text := strings.Join(screenRows(a, 9), "\n"); !strings.Contains(text, "#123") || !strings.Contains(text, "Collapse") || !strings.Contains(text, "Check routes") || strings.Contains(text, "**") {
		t.Fatal(text)
	}
	click("Collapse")
	if text := strings.Join(screenRows(a, 9), "\n"); !strings.Contains(text, "Completed") || strings.Contains(text, "Collapse") {
		t.Fatal(text)
	}
	click("Completed")
	click("Review")
	click("Check routes")
	if !strings.Contains(strings.Join(screenRows(a, 9), "\n"), "Check routes") || a.compose.editor.String() != "next request" {
		t.Fatal(screenRows(a, 9))
	}
}

func TestSwarmScrollsAssignmentsAndActivityIndependently(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.screen.SetSize(100, 35)
	a.team.mode = work.Swarm
	jobs := make([]work.Assignment, 16)
	for i := range jobs {
		id := fmt.Sprintf("Job-%d", i+1)
		jobs[i] = work.Assignment{ID: id, Revision: 1, Status: "running", Mode: "single", Title: id, Progress: fmt.Sprintf("Step-%d", i+1)}
	}
	a.team.hud = view.NewSwarmHUD(jobs)
	render := func() string {
		a.render()
		return strings.Join(screenRows(a, 35), "\n")
	}
	for n := 2; n <= 60; n++ {
		row := jobs[len(jobs)-1]
		row.Revision = uint32(n)
		row.Progress = fmt.Sprintf("Step-16 **%d**", n)
		a.team.hud.Apply(work.AssignmentUpdate{Rows: []work.Assignment{row}})
	}
	shown := render()
	if strings.Count(shown, "Job-") <= 5 || strings.Count(shown, "Step-") <= 5 || !strings.Contains(shown, "Step-16 60") || strings.Count(shown, "Step-16") != 1 {
		t.Fatal(shown)
	}
	for range len(jobs) {
		a.mouse(tcell.NewEventMouse(4, 3, tcell.WheelDown, 0))
	}
	if shown = render(); !strings.Contains(shown, "Job-16") || !strings.Contains(shown, "Step-16 60") || strings.Count(shown, "Step-16") != 1 {
		t.Fatal(shown)
	}
	for y, line := range screenRows(a, 35) {
		if strings.Contains(line, "Step-16") {
			a.mouse(tcell.NewEventMouse(4, y, tcell.WheelUp, 0))
			break
		}
	}
	if shown = render(); !strings.Contains(shown, "Job-16") || strings.Contains(shown, "Step-16") {
		t.Fatal(shown)
	}
}

func TestSwarmRestoredAssignmentsRejectStaleUpdates(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.screen.SetSize(100, 36)
	a.team.mode = work.Swarm
	rows := []work.Assignment{
		{ID: "task/7", Title: "API contract", Mode: "team", Status: "queued", Revision: 1},
		{ID: "task/8", Title: "Interface", Mode: "single", Status: "running", Revision: 1},
	}
	a.team.hud = view.NewSwarmHUD(rows)
	show := func(update work.AssignmentUpdate) string {
		a.team.hud.Apply(update)
		a.render()
		return strings.Join(screenRows(a, 36), "\n")
	}
	for i, status := range []string{"running", "suspended", "running", "completed"} {
		show(work.AssignmentUpdate{Rows: []work.Assignment{{ID: "task/7", Slot: 1, Status: status, Revision: uint32(i + 2)}}})
	}
	stale := work.Assignment{ID: "task/7", Slot: 1, Revision: 2, Status: "running", Title: "Obsolete work"}
	if got := show(work.AssignmentUpdate{Rows: []work.Assignment{stale}}); strings.Contains(got, "Obsolete work") || !strings.Contains(got, "Completed") || !strings.Contains(got, "Interface") {
		t.Fatal("late activity replaced the recovered assignment")
	}
	next := work.Assignment{ID: "task/9", Slot: 1, Title: "Next request", Mode: "single", Revision: 1, Status: "running"}
	if got := show(work.AssignmentUpdate{Replace: true, Rows: []work.Assignment{next}}); !strings.Contains(got, "Next request") || strings.Contains(got, "Interface") {
		t.Fatal("swarm board crossed request boundaries")
	}
}
