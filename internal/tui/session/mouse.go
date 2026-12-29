// Purpose: Dispatch a wheel step to the surface under the pointer and give each drag one owner.
// Pattern: Focused terminal input adapter.
// Usage: The terminal loop calls mouse for every pointer event.
// Related: internal/tui/session/scrollbar.go, internal/tui/session/text_selection.go.
package session

import "github.com/gdamore/tcell/v3"

func (a *app) mouse(e *tcell.EventMouse) {
	if a.question != nil {
		return
	}
	wheel := e.Buttons() & (tcell.WheelUp | tcell.WheelDown)
	if wheel == 0 {
		// Capture the thumb before starting selection. Resolve clicks on release.
		if a.configPanel == nil && a.scrollbarMouse(e) {
			return
		}
		a.selectionMouse(e)
		return
	}
	a.clearSelection()
	a.scrollbar.dragging = false
	delta, key := 1, tcell.KeyDown
	if wheel == tcell.WheelUp {
		delta, key = -1, tcell.KeyUp
	}
	_, y := e.Position()
	switch {
	case a.configPanel != nil:
		if a.configPanel.usage != nil || a.configPanel.details != nil {
			a.configKey(key)
		}
	case a.page == "chat" && y > 0 && y < a.scrollbar.y:
		a.team.hud.Wheel(y, delta)
	case a.page == "chat":
		w, h := a.screen.Size()
		a.scroll(delta*3, w, a.chatHeight(w, a.bodyHeight(h)))
	case a.page == "files" && a.files.filePreview != nil:
		p := a.files.filePreview
		p.Offset = max(0, p.Offset+3*delta)
	case a.page == "files":
		a.files.browser.Move(delta * 3)
	}
}
