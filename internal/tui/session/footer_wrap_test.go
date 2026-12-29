// Purpose: Verify terminal resizing keeps drafts, shortcuts and selection usable.
// Pattern: Virtual terminal layout regression tests.
// Usage: go test ./internal/tui/session -run TestFooterWrap.
// Related: internal/tui/session/render.go, internal/tui/view/footer.go, internal/tui/session/render_chat.go.
package session

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestFooterWrapKeepsDraftAndShortcutsVisible(t *testing.T) {
	a := screenFixture(t)
	a.connection.selection.Model = "chosen"
	a.chat.output.Append(strings.Repeat("history\n", 50), false)
	a.compose.editor.Set("draft")
	for _, size := range [][2]int{{240, 24}, {100, 12}, {32, 8}, {240, 24}} {
		width, height := size[0], size[1]
		a.screen.SetSize(width, height)
		a.render()
		visible := strings.Join(screenRows(a, height), "\n")
		for _, text := range []string{"draft", "chosen", "Ctrl+C"} {
			if !strings.Contains(visible, text) {
				t.Fatalf("%dx%d lost %q: %s", width, height, text, visible)
			}
		}
		if width >= 100 {
			keys := footerKeyText(a)
			for _, key := range []string{"Enter", "Shift+Enter", platformKey("Ctrl+↑/↓", "Opt+↑/↓"), "Ctrl+G", "PgUp/PgDn", "!"} {
				if !strings.Contains(keys, key) {
					t.Fatalf("missing hint %s: %s", key, keys)
				}
			}
		}
	}
}

func TestFooterWrapKeepsInputSelectionAnchored(t *testing.T) {
	for _, test := range []struct {
		text, selected, remaining string
		height, first, last       int
	}{
		{"draft text", "draft", " text", 24, 2, 6},
		{"A👩‍💻B", "👩‍💻", "AB", 24, 3, 4},
		{"first\nlast", "last", "first\n", 5, 0, 3},
	} {
		t.Run(test.selected, func(t *testing.T) {
			a := screenFixture(t)
			a.screen.SetSize(80, test.height)
			a.compose.editor.Set(test.text)
			a.render()
			y := a.inputRegion.y + a.inputRegion.window.CursorRow
			a.mouse(tcell.NewEventMouse(test.first, y, tcell.Button1, 0))
			a.render()
			a.mouse(tcell.NewEventMouse(test.last, y, tcell.Button1, 0))
			a.render()
			if current := a.inputRegion.y + a.inputRegion.window.CursorRow; current != y {
				t.Fatal("input moved while the mouse button was held")
			}
			a.mouse(tcell.NewEventMouse(test.last, y, tcell.ButtonNone, 0))
			a.render()
			if got := a.textSelection.Text(); got != test.selected {
				t.Fatalf("selection changed after footer reflow: %q", got)
			}
			a.keyEvent(tcell.NewEventKey(tcell.KeyBackspace, "", 0))
			if a.compose.editor.String() != test.remaining {
				t.Fatalf("selection deleted wrong input: %q", a.compose.editor.String())
			}
		})
	}
}
