// Purpose: Verify contextual bottom keymaps reserve space and describe actual focused controls.
// Pattern: Terminal layout tests.
// Usage: go test ./internal/tui/session -run TestKeymap.
// Related: internal/tui/session/render.go, internal/tui/session/hints.go, internal/tui/session/render_files.go.
package session

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestKeymapMatchesFocusedScreen(t *testing.T) {
	for _, test := range []struct{ page, want string }{
		{"chat", "전송"}, {"model", "다음 값"}, {"language", "다음 값"}, {"files", "입력"},
	} {
		t.Run(test.page, func(t *testing.T) {
			a := fixture(t)
			a.page = test.page
			a.choices = []string{"one", "two"}
			if test.page == "files" {
				a.openFiles(".")
				finishBrowserIO(t, a)
			}
			a.render()
			footer := footerKeyText(a)
			if !strings.Contains(footer, test.want) || !strings.Contains(footer, "Ctrl+C") {
				t.Fatalf("footer=%q", footer)
			}
		})
	}
	a := fixture(t)
	typeInput(a, "!mo")
	a.render()
	footer := footerKeyText(a)
	if !strings.Contains(footer, "실행") || !strings.Contains(footer, "Tab") {
		t.Fatalf("command footer=%q", footer)
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	if a.page != "model" || a.compose.editor.String() != "" {
		t.Fatal("Enter completed instead of executing")
	}
}

func TestKeymapKeepsMultilineEditorAboveFooter(t *testing.T) {
	a := fixture(t)
	a.chat.output.Append(strings.Repeat("history\n", 40)+"latest", false)
	a.compose.editor.Set("first\nsecond")
	a.screen.SetSize(32, 12)
	a.render()
	if strings.TrimSpace(screenLine(a.screen, a.inputRegion.y+len(a.inputRegion.window.Rows)-1, 32)) != "second" {
		t.Fatal("editor not above reserved footer")
	}
	if !strings.Contains(footerKeyText(a), "Ctrl+C") {
		t.Fatal("footer not anchored at bottom")
	}
	a.screen.SetSize(12, 4)
	a.render()
	if a.compose.editor.String() != "first\nsecond" {
		t.Fatal("small terminal changed editor")
	}
}

func footerKeyText(a *app) string {
	w, h := a.screen.Size()
	var text strings.Builder
	for y := h - a.footerRows + 1; y < h; y++ {
		text.WriteString(screenLine(a.screen, y, w))
		text.WriteByte('\n')
	}
	return text.String()
}

func TestCommandCandidateEnterExecutesEveryCommand(t *testing.T) {
	for _, test := range []struct{ name, page string }{
		{"!model", "model"}, {"!language", "language"}, {"!dir", "files"}, {"!quit", "chat"}, {"!new", "chat"},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := fixture(t)
			typeInput(a, "!")
			selected := false
			for index, hint := range a.compose.commandHints {
				if hint.Name == test.name {
					a.compose.commandIndex = index
					selected = true
				}
			}
			if !selected {
				t.Fatal("command missing")
			}
			a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
			if a.page != test.page || a.compose.commandOpen {
				t.Fatalf("command not executed: page=%s", a.page)
			}
			if (test.name == "!quit" || test.name == "!new") && !a.exit {
				t.Fatal("quit did not exit")
			}
		})
	}
	a := fixture(t)
	a.work.state = workerSetup
	typeInput(a, "!mo")
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	if a.page != "chat" || !a.work.state.active() || a.compose.editor.String() != "!model" {
		t.Fatal("command selection bypassed active-task guard")
	}
}

func TestSessionKeysStayInFooterAndInfoScrolls(t *testing.T) {
	a := screenFixture(t)
	key := func(k tcell.Key) { a.keyEvent(tcell.NewEventKey(k, "", 0)); a.render() }
	a.screen.SetSize(72, 18)
	typeInput(a, "!mode")
	key(tcell.KeyEnter)
	if !strings.Contains(footerKeyText(a), "Enter") || strings.Contains(footerKeyText(a), "F1") {
		t.Fatal(footerKeyText(a))
	}
	key(tcell.KeyEscape)
	a.screen.SetSize(44, 8)
	a.showConfig()
	a.render()
	key(tcell.KeyEnd)
	if !strings.Contains(strings.Join(screenRows(a, 8), " "), "MCP") {
		t.Fatal(screenRows(a, 8))
	}
	key(tcell.KeyHome)
	if !strings.Contains(screenLine(a.screen, 0, 44), a.language.Text("Session")) {
		t.Fatal(screenRows(a, 8))
	}
}
