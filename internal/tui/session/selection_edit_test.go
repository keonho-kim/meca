// Purpose: Verify source-backed selection copies and deletes exact input without changing transcript records.
// Pattern: Virtual terminal interaction tests.
// Usage: go test ./internal/tui/session -run 'TestInputSelection|TestTranscriptSelection|TestFieldSelection'.
// Related: internal/tui/session/text_selection.go, internal/tui/session/input_region.go.
package session

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
)

func drag(a *app, x1, y1, x2, y2 int) {
	a.mouse(tcell.NewEventMouse(x1, y1, tcell.Button1, 0))
	a.mouse(tcell.NewEventMouse(x2, y2, tcell.Button1, 0))
	a.mouse(tcell.NewEventMouse(x2, y2, tcell.ButtonNone, 0))
}

func TestInputSelectionDeletesWholeGrapheme(t *testing.T) {
	a := screenFixture(t)
	a.compose.editor.Set("A👩‍💻B a\u0301Z")
	a.render()
	y := a.inputRegion.y
	drag(a, 4, y, 3, y)
	a.press(tcell.KeyBackspace)
	if a.compose.editor.String() != "AB a\u0301Z" || a.compose.editor.Cursor != 1 || a.textSelection.Active() {
		t.Fatalf("selection deletion: %q", a.compose.editor.String())
	}
}

func TestInputSelectionPreservesSoftWrapsAndSpaces(t *testing.T) {
	a := screenFixture(t)
	a.screen.SetSize(16, 18)
	want := "abcdefghi 👩‍💻 xyz\n  tail  "
	a.compose.editor.Set(want)
	a.render()
	r := a.inputRegion
	drag(a, 0, r.y, 15, r.y+len(r.window.Rows)-1)
	if got := a.textSelection.Text(); got != want {
		t.Fatalf("copy %q, want %q", got, want)
	}
	a.press(tcell.KeyBackspace)
	if a.compose.editor.String() != "" {
		t.Fatal("wrapped selection was not deleted")
	}
}

func TestInputSelectionCopyThenTypingClearsSelection(t *testing.T) {
	a := screenFixture(t)
	screen := &clipboardScreen{Screen: a.screen}
	a.screen = screen
	a.compose.editor.Set("draft text")
	a.render()
	y := a.inputRegion.y
	drag(a, 2, y, 6, y)
	a.press(tcell.KeyCtrlC)
	if screen.copied != "draft" {
		t.Fatalf("copied %q", screen.copied)
	}
	a.chat.stream = "new response while selecting"
	a.render()
	if !strings.Contains(screenLine(a.screen, 1, 80), "new response") {
		t.Fatal("selection froze unrelated screen content")
	}
	a.runes("x")
	a.render()
	if a.textSelection.Active() || a.compose.editor.String() != "draft textx" {
		t.Fatal("typing retained selection")
	}
}

func TestTranscriptSelectionCopiesSoftWrapsWithoutEditingDraft(t *testing.T) {
	a := screenFixture(t)
	a.screen.SetSize(16, 24)
	want := "  long line with spaces   \nnext  "
	a.chat.output.Append(want, false)
	a.compose.editor.Set("keep draft")
	a.render()
	lines := a.chat.chatVisible
	drag(a, 0, 1, 15, len(lines))
	if got := a.textSelection.Text(); got != want {
		t.Fatalf("copy %q, want %q", got, want)
	}
	a.press(tcell.KeyBackspace)
	if a.compose.editor.String() != "keep draft" || a.chat.output.Blocks[0].Text != want {
		t.Fatal("transcript selection changed text")
	}
}

func TestFieldSelectionDeletesSelectedEndpoint(t *testing.T) {
	a := screenFixture(t)
	a.openModel()
	a.connection.modelForm.Row, a.connection.modelForm.Editing = modelsettings.Endpoint, true
	a.connection.modelForm.Endpoint.Set("localhost")
	a.render()
	r := a.inputRegion
	drag(a, r.x, r.y, r.x+4, r.y)
	if a.textSelection.Text() != "local" {
		t.Fatal("field selection copied its label or padding")
	}
	a.press(tcell.KeyBackspace)
	if a.connection.modelForm.Endpoint.String() != "host" {
		t.Fatal(a.connection.modelForm.Endpoint.String())
	}
}

func TestInputSelectionRejectsUnpaintedRevision(t *testing.T) {
	a := screenFixture(t)
	a.compose.editor.Set("old text")
	a.render()
	y := a.inputRegion.y
	a.compose.editor.Set("new unsent draft")
	drag(a, 2, y, 5, y)
	a.press(tcell.KeyBackspace)
	if a.compose.editor.String() != "new unsent draft" {
		t.Fatal("stale screen selection edited newer input")
	}
}

func TestTranscriptSelectionKeepsItsVisibleRows(t *testing.T) {
	a := screenFixture(t)
	a.chat.output.Append("keep this source", false)
	a.render()
	drag(a, 0, 1, 15, 1)
	a.chat.stream = strings.Repeat("new streamed line\n\n", 50)
	a.render()
	if !strings.Contains(screenLine(a.screen, 1, 80), "keep this source") {
		t.Fatal("stream moved selected transcript")
	}
	a.press(tcell.KeyEscape)
	a.render()
	if strings.Contains(screenLine(a.screen, 1, 80), "keep this source") {
		t.Fatal("selection dismissal did not resume projection")
	}
}
