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

	"github.com/gdamore/tcell/v3"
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
			load := Pages(rows)
			screen := pickerScreen(t, 80, 12)
			var keys []*tcell.EventKey
			for range tc.down {
				keys = append(keys, pickerKey(tcell.KeyDown))
			}
			for range tc.up {
				keys = append(keys, pickerKey(tcell.KeyUp))
			}
			ctx := pickerInput(t, screen, append(keys, pickerKey(tcell.KeyEnter))...)
			selected, ok, err := Select(ctx, screen, load, sessionstate.Session{ProjectRoot: project, DisplayRoot: project}, config.LanguageAuto)
			if err != nil || !ok || selected.ID != tc.want || selected.ProjectRoot != project {
				t.Fatalf("selected=%+v ok=%t err=%v", selected, ok, err)
			}
		})
	}
}

func TestSelectionSearchesAllProjectsOnDemand(t *testing.T) {
	screen := pickerScreen(t, 36, 12)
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
	ctx := pickerInput(t, screen,
		tcell.NewEventKey(tcell.KeyRune, "/", 0),
		tcell.NewEventKey(tcell.KeyRune, "draft", 0),
		pickerKey(tcell.KeyTab),
		tcell.NewEventKey(tcell.KeyCtrlR, "", tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyRune, "final", 0),
		pickerKey(tcell.KeyEnter), pickerKey(tcell.KeyEnter))
	got, ok, err := Select(ctx, screen, Pages(nil), sessionstate.Session{}, config.LanguageEnglish, catalog)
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

func TestUnavailableConversationDoesNotBlockNewSelection(t *testing.T) {
	screen := pickerScreen(t, 80, 12)
	ctx := pickerInput(t, screen, pickerKey(tcell.KeyDown), pickerKey(tcell.KeyEnter), pickerKey(tcell.KeyUp), pickerKey(tcell.KeyEnter))
	load := Pages([]sessionstate.Conversation{{Session: sessionstate.Session{ID: "session_AAAAAAAAAAAAAAAAAAAAAAAAAA"}, Unavailable: "unsupported saved schema"}})
	newSession := sessionstate.Session{ProjectRoot: t.TempDir()}
	selected, ok, err := Select(ctx, screen, load, newSession, config.LanguageAuto)
	if err != nil || !ok || selected != newSession || ctx.Err() != nil {
		t.Fatalf("unsupported entry blocked a new conversation: %+v %t %v", selected, ok, err)
	}
}

func TestBranchSelectionRecoversAfterUnavailableAnswer(t *testing.T) {
	screen := pickerScreen(t, 80, 16)
	row := sessionstate.Conversation{Session: sessionstate.Session{ID: "prior"}, LastRequest: "saved work"}
	keys := []*tcell.EventKey{pickerKey(tcell.KeyDown), tcell.NewEventKey(tcell.KeyCtrlB, "", tcell.ModCtrl), pickerKey(tcell.KeyUp), pickerKey(tcell.KeyEnter), pickerKey(tcell.KeyDown), pickerKey(tcell.KeyEnter)}
	ctx := pickerInput(t, screen, keys...)
	attempts := 0
	catalog := Catalog{Branch: func(_ context.Context, from sessionstate.Conversation, back int) (sessionstate.Session, error) {
		attempts++
		if from.ID != "prior" || back != 0 {
			return sessionstate.Session{}, fmt.Errorf("answer unavailable")
		}
		return sessionstate.Session{ID: "branch"}, nil
	}}
	selected, ok, err := Select(ctx, screen, Pages([]sessionstate.Conversation{row}), sessionstate.Session{}, config.LanguageAuto, catalog)
	if err != nil || !ok || selected.ID != "branch" || attempts != 2 {
		t.Fatal("branch could not be corrected without leaving the picker", selected, err)
	}
}
