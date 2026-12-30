// Purpose: Verify bracketed paste is one literal edit and never dispatches pasted commands.
// Pattern: Terminal input contract tests.
// Usage: go test ./internal/tui/session -run TestPaste.
// Related: internal/tui/session/paste.go, internal/tui/session/event_loop.go.
package session

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestPasteCommitsOneEditWithoutExecuting(t *testing.T) {
	a := screenFixture(t)
	a.compose.editor.Set("draft ")
	revision := a.compose.editor.Revision()
	a.terminalEvent(tcell.NewEventPaste(true))
	typeInput(a, "!quit")
	a.press(tcell.KeyEnter)
	typeInput(a, "한글 👩‍💻")
	if a.exit || a.compose.editor.String() != "draft " {
		t.Fatal("paste executed or edited before closing boundary")
	}
	a.terminalEvent(tcell.NewEventPaste(false))
	if a.exit || a.compose.editor.String() != "draft !quit\n한글 👩‍💻" || a.compose.editor.Revision() != revision+1 {
		t.Fatal("paste was not one literal edit")
	}
}

func TestPasteKeepsTerminalLineFeed(t *testing.T) {
	a := screenFixture(t)
	a.terminalEvent(tcell.NewEventPaste(true))
	typeInput(a, "first")
	a.press(tcell.KeyCtrlJ)
	typeInput(a, "second")
	a.terminalEvent(tcell.NewEventPaste(false))
	if a.compose.editor.String() != "first\nsecond" {
		t.Fatalf("terminal LF lost: %q", a.compose.editor.String())
	}
}
