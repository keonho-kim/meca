// Purpose: Route queued-message editing keys before chat commands or active-agent controls.
// Pattern: Keyboard input adapter.
// Usage: Chat routes queue deletion before text selection and other edits before agent controls.
// Related: internal/tui/session/keys.go, internal/tui/session/pending_edit.go, internal/tui/input/keys.go.
package session

import (
	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/tui/input"
)

func (a *app) pendingEditKey(e *tcell.EventKey) bool {
	if a.page != "chat" {
		return false
	}
	arrow := e.Key() == tcell.KeyLeft || e.Key() == tcell.KeyRight || e.Key() == tcell.KeyUp || e.Key() == tcell.KeyDown
	if e.Modifiers() == tcell.ModShift && arrow {
		forward := e.Key() == tcell.KeyRight || e.Key() == tcell.KeyDown
		if a.compose.queued.Edit == nil && (!a.canEditPending() || forward) {
			return false
		}
		delta := -1
		if forward {
			delta = 1
		}
		a.navigatePending(delta)
		return true
	}
	if a.compose.queued.Edit == nil {
		return false
	}
	switch e.Key() {
	case tcell.KeyEscape:
		a.closePendingEdit()
	case tcell.KeyEnter:
		if e.Modifiers() == tcell.ModShift {
			a.compose.editor.Insert("\n")
		} else if e.Modifiers() == 0 {
			a.savePendingEdit()
		}
	case tcell.KeyTab:
		if e.Modifiers() == 0 {
			a.savePendingEdit()
		}
	case tcell.KeyUp, tcell.KeyDown:
		if e.Modifiers() == 0 {
			delta := -1
			if e.Key() == tcell.KeyDown {
				delta = 1
			}
			width, _ := a.screen.Size()
			a.compose.editor.MoveVertical(delta, width)
		}
	case tcell.KeyCtrlO, tcell.KeyPgUp, tcell.KeyPgDn:
		return false
	default:
		input.EditMessageKey(&a.compose.editor, e)
	}
	return true
}

func (a *app) pendingDeleteKey(e *tcell.EventKey) bool {
	if a.page != "chat" || a.compose.queued.Edit == nil || e.Key() != tcell.KeyBackspace ||
		(e.Modifiers() != tcell.ModCtrl && e.Modifiers() != tcell.ModMeta) {
		return false
	}
	a.clearSelection()
	a.compose.queued.DeleteSelected()
	a.closePendingEdit()
	return true
}
