// Purpose: Verify command suggestions and input handling in the terminal.
// Pattern: Terminal behavior tests.
// Usage: go test ./internal/tui/session -run TestCommandHints.
// Related: internal/tui/session/hints.go, internal/tui/session/render.go.
package session

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
)

func typeInput(a *app, value string) {
	for _, r := range value {
		a.runes(string(r))
	}
}
func TestCommandHints(t *testing.T) {
	a := screenFixture(t)
	typeInput(a, "!")
	a.render()
	hints := strings.Join(screenRows(a, a.inputRegion.y), " ")
	for _, command := range []string{"!model", "!dir", "!new", "!quit", "!mode", "!config"} {
		if !strings.Contains(hints, command) {
			t.Fatalf("command missing above editor: %s", command)
		}
	}
	a.press(tcell.KeyTab)
	if a.compose.editor.String() != "!model" || a.page != "chat" {
		t.Fatal("completion executed the command")
	}
	a.press(tcell.KeyEnter)
	if a.page != "model" {
		t.Fatalf("completed command did not execute: %s", a.page)
	}
	a.page = "chat"
	typeInput(a, "!dir")
	a.render()
	if !strings.Contains(screenLine(a.screen, a.inputRegion.y-1, 80), "!dir") || strings.Contains(screenLine(a.screen, 4, 80), "!model") {
		t.Fatal("prefix did not filter commands")
	}
	a.press(tcell.KeyCtrlU)
	typeInput(a, "!")
	a.press(tcell.KeyEscape)
	a.render()
	if a.compose.editor.String() != "!" || a.compose.commandOpen || strings.Contains(screenLine(a.screen, 15, 80), "!model") {
		t.Fatal("Escape must preserve input and dismiss hints")
	}
}
func TestCommandHintsIgnoreTextArgumentsAndPaste(t *testing.T) {
	for _, value := range []string{"explain !model", "!dir src/", "!model\ntext"} {
		a := screenFixture(t)
		typeInput(a, value)
		a.render()
		if strings.Contains(screenLine(a.screen, 16, 80), "!model") {
			t.Fatalf("hints opened in message or argument: %q", value)
		}
	}
	a := screenFixture(t)
	a.pasteBoundary(true)
	typeInput(a, "!")
	a.render()
	if strings.Contains(screenLine(a.screen, 16, 80), "!model") {
		t.Fatal("paste opened interactive hints")
	}
}
func TestCommandHintsPreserveShiftEnter(t *testing.T) {
	a := screenFixture(t)
	typeInput(a, "!")
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModShift))
	a.render()
	if a.compose.editor.String() != "!\n" || strings.Contains(screenLine(a.screen, 4, 80), "!model") {
		t.Fatal("Shift+Enter completed a command instead of inserting a newline")
	}
}
