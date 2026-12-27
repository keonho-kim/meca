// Purpose: Verify new-conversation selection and keyboard navigation across conversation pages.
// Pattern: Virtual-terminal behavior tests.
// Usage: go test ./internal/tui/startup -run TestSelection.
// Related: internal/tui/startup/resume.go.
package startup

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/keonho-kim/meca/internal/config"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

func TestSelectionNewAndPagedConversations(t *testing.T) {
	for _, tc := range []struct {
		name            string
		count, down, up int
		want            string
	}{
		{"new with history", 2, 0, 0, ""}, {"empty project", 0, 0, 0, ""},
		{"first", 2, 1, 0, "0"}, {"second page", 101, 101, 0, "100"},
		{"back to new", 101, 101, 101, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			var rows []sessionstate.Conversation
			for i := 0; i < tc.count; i++ {
				rows = append(rows, sessionstate.Conversation{Session: sessionstate.Session{ID: fmt.Sprint(i), ProjectRoot: project, DisplayRoot: project}, Summary: fmt.Sprint(i)})
			}
			load := func(_ context.Context, offset, limit int) ([]sessionstate.Conversation, error) {
				if offset >= len(rows) {
					return nil, nil
				}
				return rows[offset:min(offset+limit, len(rows))], nil
			}
			terminal := vt.NewMockTerm(vt.MockOptSize{X: 36, Y: 12})
			screen, err := tcell.NewTerminfoScreenFromTty(terminal)
			if err != nil {
				t.Fatal(err)
			}
			if err = screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			screen.SetSize(80, 12)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			done := make(chan struct{})
			go func() {
				defer close(done)
				keys := []tcell.Key{}
				for i := 0; i < tc.down; i++ {
					keys = append(keys, tcell.KeyDown)
				}
				for i := 0; i < tc.up; i++ {
					keys = append(keys, tcell.KeyUp)
				}
				keys = append(keys, tcell.KeyEnter)
				for _, key := range keys {
					select {
					case screen.EventQ() <- tcell.NewEventKey(key, "", 0):
					case <-ctx.Done():
						return
					}
				}
			}()
			selected, ok, err := Select(ctx, screen, load, sessionstate.Session{ProjectRoot: project, DisplayRoot: project}, config.LanguageAuto)
			cancel()
			<-done
			if err != nil || !ok || selected.ID != tc.want || selected.ProjectRoot != project {
				t.Fatalf("selected=%+v ok=%t err=%v", selected, ok, err)
			}
		})
	}
}

func TestSelectionSearchesAllProjectsOnDemand(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: 36, Y: 12}))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	other, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := sessionstate.Session{ID: "other", ProjectRoot: other, DisplayRoot: filepath.Join(other, "my-project")}
	row := sessionstate.Conversation{Session: want, Updated: "2026-12-27T01:12:00Z", LastRequest: "Review latest draft"}
	var finder sqlite.TitleSearch
	catalog := Catalog{
		Scope: func(_ context.Context, all bool) (Conversations, error) {
			if !all {
				t.Fatal("expected all projects")
			}
			finder = sqlite.TitleSearch{Items: []sessionstate.Conversation{
				{Session: sessionstate.Session{ID: "skip", ProjectRoot: other}, Summary: "unrelated"},
				{Session: sessionstate.Session{ID: "edit", ProjectRoot: other}, Summary: "old draft"},
				row,
			}}
			return Pages(finder.Items), nil
		},
		Find: finder.Find,
		Save: func(_ context.Context, row sessionstate.Conversation) error {
			finder.Replace(row)
			return nil
		},
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, e := range []*tcell.EventKey{
			tcell.NewEventKey(tcell.KeyRune, "/", 0),
			tcell.NewEventKey(tcell.KeyRune, "draft", 0),
			tcell.NewEventKey(tcell.KeyTab, "", 0),
			tcell.NewEventKey(tcell.KeyCtrlR, "", tcell.ModCtrl),
			tcell.NewEventKey(tcell.KeyRune, "final", 0),
			tcell.NewEventKey(tcell.KeyEnter, "", 0),
			tcell.NewEventKey(tcell.KeyEnter, "", 0),
		} {
			select {
			case screen.EventQ() <- e:
			case <-ctx.Done():
				return
			}
		}
	}()
	got, ok, err := Select(ctx, screen, Pages(nil), sessionstate.Session{}, config.LanguageEnglish, catalog)
	<-done
	if err != nil || !ok || got != want || finder.Items[1].Summary != "final" {
		t.Fatal(got, ok, err)
	}
	var rendered strings.Builder
	w, h := screen.Size()
	for y := 0; y < h; y++ {
		for x := 0; x < w; {
			cell, _, width := screen.Get(x, y)
			rendered.WriteString(cell)
			x += max(1, width)
		}
	}
	if !strings.Contains(rendered.String(), "my-project") {
		t.Fatal("selected project hidden in search", rendered.String())
	}
}
