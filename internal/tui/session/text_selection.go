// Purpose: Route visible text dragging and clipboard requests ahead of application shortcuts.
// Pattern: Session presentation controller.
// Usage: Mouse and keyboard handlers call these methods on the event-loop owner.
// Related: internal/tui/selection/selection.go, internal/tui/session/keys.go, internal/tui/session/keymap.go.
package session

import (
	"slices"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/tui/input"
)

func (a *app) selectionMouse(e *tcell.EventMouse) {
	x, y := e.Position()
	if e.Buttons()&tcell.Button1 != 0 {
		if a.textSelection.Dragging() {
			a.textSelection.Move(x, y)
			return
		}
		_, h := a.screen.Size()
		body := h - a.footerRows
		if a.footerRows == 0 {
			body = a.bodyHeight(h)
		}
		a.clearSelection()
		a.textSelection.Begin(a.screen, x, y, 1, body-1)
		if !a.textSelection.Dragging() {
			return
		}
		a.selectionPage = a.page
		a.textSelection.Sources(a.selectionSources)
		if a.inputRegion.contains(x, y) {
			a.selectionInput = a.inputRegion
		} else if a.page == "chat" && a.configPanel == nil {
			a.chat.selectedTranscript = slices.Clone(a.chat.chatVisible)
		}
		return
	}
	if !a.textSelection.Dragging() || e.Buttons() != tcell.ButtonNone {
		return
	}
	a.textSelection.Move(x, y)
	clicked := a.textSelection.Release()
	if a.textSelection.Active() {
		// The terminal can consume the shortcut before it reaches the PTY.
		a.copySelection()
		return
	}
	input := a.selectionInput
	a.clearSelection()
	if !clicked || a.configPanel != nil {
		return
	}
	if a.page == "chat" {
		if y > 0 && y < a.scrollbar.y && a.team.hud.ClickRow(y) {
			return
		}
		if row := y - a.scrollbar.y; row >= 0 && row < len(a.chat.chatVisible) {
			line := a.chat.chatVisible[row]
			if a.chat.chatProjection.layout.ToolAt(line.ID, &a.chat.chatProjection.tools) {
				a.toggleToolsAt(&line.ID)
				return
			}
		}
	}
	if input.contains(x, y) && input.editor.Revision() == input.revision {
		input.editor.MoveTo(input.window.Offset(x-input.x, y-input.y, false))
	}
}

func commandCopy(e *tcell.EventKey) bool {
	mod := e.Modifiers() & (tcell.ModCtrl | tcell.ModShift | tcell.ModAlt | tcell.ModMeta | tcell.ModHyper)
	switch mod {
	case tcell.ModCtrl:
		return e.Key() == tcell.KeyInsert
	case tcell.ModMeta, tcell.ModCtrl | tcell.ModShift:
		return e.Key() == tcell.KeyCtrlC || e.Key() == tcell.KeyRune && (strings.EqualFold(e.Str(), "c") || e.Physical() == tcell.KeyC)
	}
	return false
}

// The caller dispatches only key presses outside bracketed paste.
func (a *app) selectionKey(e *tcell.EventKey) bool {
	if commandCopy(e) || input.ExitKey(e) && a.textSelection.Active() {
		if a.textSelection.Active() {
			a.copySelection()
		}
		return true
	}
	if !a.textSelection.Active() && !a.textSelection.Dragging() {
		return false
	}
	defer a.clearSelection()
	switch e.Key() {
	case tcell.KeyEscape:
		return true
	case tcell.KeyBackspace, tcell.KeyDelete:
		a.deleteSelection()
		return true
	}
	return false
}
