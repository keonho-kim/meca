// Purpose: Verify exit keys and !quit close the resume screen through its native event queue.
// Pattern: Terminal lifecycle tests.
// Usage: go test ./internal/tui/startup -run TestResumeExit.
// Related: internal/tui/startup/resume.go, internal/tui/input/exit.go.
package startup

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/keonho-kim/meca/internal/config"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

// Send events from one producer and join it before closing the screen,
// even if Select returns before consuming every key.
func pickerInput(t *testing.T, screen tcell.Screen, events ...*tcell.EventKey) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, event := range events {
			select {
			case screen.EventQ() <- event:
			case <-ctx.Done():
				return
			}
		}
	}()
	t.Cleanup(func() { cancel(); <-done })
	return ctx
}

func pickerKey(key tcell.Key) *tcell.EventKey { return tcell.NewEventKey(key, "", 0) }

func TestResumeExit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		events []*tcell.EventKey
	}{
		{"Ctrl+C", []*tcell.EventKey{pickerKey(tcell.KeyCtrlC)}},
		{"!quit", []*tcell.EventKey{tcell.NewEventKey(tcell.KeyRune, "!quit", 0), pickerKey(tcell.KeyEnter)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := pickerScreen(t, 80, 12)
			ctx := pickerInput(t, screen, tc.events...)
			_, ok, err := Select(ctx, screen, Pages(nil), sessionstate.Session{}, config.LanguageAuto)
			if err != nil || ok || ctx.Err() != nil {
				t.Fatal("exit selected a conversation or timed out", err, ctx.Err())
			}
		})
	}
}

func TestResumeSelectsDiscoveredSessionFile(t *testing.T) {
	ctx := t.Context()
	sessions, err := sqlite.OpenSessions(filepath.Join(t.TempDir(), "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store, err := sessions.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	expected := store.Session()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	screen := pickerScreen(t, 80, 12)
	ctx = pickerInput(t, screen, pickerKey(tcell.KeyDown), pickerKey(tcell.KeyEnter))
	rows, err := sessions.Conversations(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	selected, ok, err := Select(ctx, screen, Pages(rows), sessionstate.Session{ProjectRoot: project, DisplayRoot: project}, config.LanguageAuto)
	if err != nil || !ok || selected != expected {
		t.Fatalf("selection=%+v ok=%t err=%v", selected, ok, err)
	}
	reopened, err := sessions.Open(ctx, selected.ProjectRoot, selected.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
}

func pickerScreen(t *testing.T, width, height int) tcell.Screen {
	t.Helper()
	screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: vt.Col(width), Y: vt.Row(height)}))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(width, height)
	return screen
}

func emptyPicker(t *testing.T, width, height int, language config.Language) tcell.Screen {
	t.Helper()
	screen := pickerScreen(t, width, height)
	ctx := pickerInput(t, screen, pickerKey(tcell.KeyEnter))
	_, ok, err := Select(ctx, screen, Pages(nil), sessionstate.Session{}, language)
	if err != nil || !ok {
		t.Fatal("picker selection failed", err)
	}
	return screen
}
