// Purpose: Exercise window transitions with real surface sources and a temporary user configuration.
// Pattern: Event-driven integration test without a GUI or a model.
// Usage: go test -race ./internal/desktop/monitor
// Related: internal/desktop/monitor/room.go, internal/runtime/surface/registry.go.
package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func TestRoomLifecycle(t *testing.T) {
	state := t.TempDir()
	r := New(state)
	if on, err := r.Enabled(); !on || err != nil {
		t.Fatal(on, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	actions := make(chan Action, 12)
	go func() { defer close(done); r.Run(ctx, func(action Action) { actions <- action }) }()
	defer func() { cancel(); <-done }()
	expect := func(want Action) {
		t.Helper()
		select {
		case got := <-actions:
			if got != want {
				t.Fatal(got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("missing window transition", want)
		}
	}
	join := func(kind, workspace string) *surface.Source {
		observer := surface.Observer{Registry: r.Registry(), Workspace: workspace}
		return observer.Attach(surface.WithConversation(ctx, "session"), kind, func(context.Context, *surface.Source) (surface.Frame, error) {
			t.Error("opening a window took a frame without a viewer")
			return surface.Frame{}, nil
		})
	}
	one := join("browser", "project")
	expect(Show)
	two := join("desktop", "second")
	views, revision := r.Registry().RoomViews(ctx, 0)
	if len(views) != 2 || r.Registry().Lookup("project", "session", two.ID) != nil {
		t.Fatal("scoped views escaped their conversation")
	}
	if r.Registry().RoomCapture(two.ID) == nil {
		t.Fatal("missing second surface")
	}
	two.Advance()
	views, next := r.Registry().RoomViews(ctx, revision)
	if next == revision || len(views) != 2 || views[1].ID != two.ID || views[1].Revision == 0 || views[0].Revision != 0 {
		t.Fatal("an action should refresh only its own surface", views)
	}
	gone, abort := context.WithCancel(ctx)
	abort()
	if views, _ := r.Registry().RoomViews(gone, next); views != nil {
		t.Fatal("cancelled watch returned stale views")
	}
	one.Detach()
	r.Open()
	expect(Focus)
	if err := r.Set(ctx, false); err != nil {
		t.Fatal(err)
	}
	expect(Close)
	if on, err := New(state).Enabled(); on || err != nil {
		t.Fatal(on, err)
	}
	if _, err := config.Update(ctx, state, func(cfg *config.Config) { cfg.UI.MonitoringRoom = true }); err != nil {
		t.Fatal(err)
	}
	expect(Show)
	two.Detach()
	expect(Close)
	if r.Registry().RoomCapture(two.ID) != nil {
		t.Fatal("closed source still available")
	}
	join("desktop", "project").Detach()
}

func TestCoalescedRoomChanges(t *testing.T) {
	var state activity
	if state.next(1, false, false) != None || state.next(1, true, false) != Show || state.next(1, true, false) != None || state.next(2, true, false) != Show {
		t.Fatal("automatic window must open once per activity burst")
	}
}
