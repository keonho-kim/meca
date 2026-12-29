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

func TestResumeExit(t *testing.T) {
	for _, name := range []string{"Ctrl+C", "!quit"} {
		t.Run(name, func(t *testing.T) {
			store, err := sqlite.OpenSessions(filepath.Join(t.TempDir(), "sessions"))
			if err != nil {
				t.Fatal(err)
			}
			screen := pickerScreen(t, 80, 12)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			finished := make(chan struct{})
			errors := make(chan error, 1)
			load := snapshotPages(t, store)
			go func() {
				defer close(finished)
				_, selected, err := Select(ctx, screen, load, sessionstate.Session{}, config.LanguageAuto)
				if selected {
					t.Error("exit selected a conversation")
				}
				errors <- err
			}()
			defer func() { cancel(); <-finished }()
			if name == "Ctrl+C" {
				screen.EventQ() <- tcell.NewEventKey(tcell.KeyCtrlC, "", 0)
			} else {
				screen.EventQ() <- tcell.NewEventKey(tcell.KeyRune, "!quit", 0)
				screen.EventQ() <- tcell.NewEventKey(tcell.KeyEnter, "", 0)
			}
			select {
			case err := <-errors:
				if err != nil {
					t.Fatal(err)
				}
				if ctx.Err() != nil {
					t.Fatal("exit only happened after timeout")
				}
			case <-ctx.Done():
				t.Fatal("resume did not exit")
			}
		})
	}
}

func TestResumeSelectsDiscoveredSessionFile(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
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
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		select {
		case screen.EventQ() <- tcell.NewEventKey(tcell.KeyDown, "", 0):
		case <-ctx.Done():
			return
		}
		select {
		case screen.EventQ() <- tcell.NewEventKey(tcell.KeyEnter, "", 0):
		case <-ctx.Done():
		}
	}()
	selected, ok, err := Select(ctx, screen, snapshotPages(t, sessions), sessionstate.Session{ProjectRoot: project, DisplayRoot: project}, config.LanguageAuto)
	<-finished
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

func snapshotPages(t *testing.T, sessions *sqlite.Sessions) Conversations {
	t.Helper()
	snapshot, err := sessions.Conversations(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	return Pages(snapshot)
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
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case screen.EventQ() <- tcell.NewEventKey(tcell.KeyEnter, "", 0):
		case <-ctx.Done():
		}
	}()
	load := func(context.Context, int, int) ([]sessionstate.Conversation, error) { return nil, nil }
	_, ok, err := Select(ctx, screen, load, sessionstate.Session{}, language)
	cancel()
	<-done
	if err != nil || !ok {
		t.Fatal("picker selection failed", err)
	}
	return screen
}
