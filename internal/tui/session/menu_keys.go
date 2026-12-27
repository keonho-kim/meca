// Purpose: Route menu navigation, preview scrolling and closing on the terminal event loop.
// Pattern: Presentation input handler.
// Usage: Called by the session key router when a menu owns focus.
// Related: internal/tui/session/keys.go, internal/tui/session/menus.go, internal/tui/session/model.go.
package session

import (
	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/tui/input"
)

func (a *app) menuKey(e *tcell.EventKey) {
	if a.page == "skills" && a.skills.document != nil {
		switch e.Key() {
		case tcell.KeyEscape, tcell.KeyLeft:
			a.chooseSkill()
			return
		case tcell.KeyUp:
			a.previewOffset = max(0, a.previewOffset-1)
			return
		case tcell.KeyDown:
			a.previewOffset++
			return
		case tcell.KeyHome:
			a.previewOffset = 0
			return
		case tcell.KeyEnd:
			if a.skills.preview != nil {
				a.previewOffset = a.skills.preview.Count()
			}
			return
		case tcell.KeyPgDn:
			a.previewOffset += a.menuPageSize()
			return
		case tcell.KeyPgUp:
			a.previewOffset = max(0, a.previewOffset-a.menuPageSize())
			return
		}
	}
	if e.Key() == tcell.KeyEscape {
		a.page = "chat"
		a.closeSkills()
		a.menuInput.Set("")
		return
	}
	switch e.Key() {
	case tcell.KeyPgUp:
		a.choice = max(0, a.choice-a.menuPageSize())
	case tcell.KeyPgDn:
		a.choice = min(max(0, len(a.choices)-1), a.choice+a.menuPageSize())
	case tcell.KeyHome:
		a.choice = 0
	case tcell.KeyEnd:
		a.choice = max(0, len(a.choices)-1)
	case tcell.KeyUp:
		a.choice = max(0, a.choice-1)
	case tcell.KeyDown:
		a.choice = min(max(0, len(a.choices)-1), a.choice+1)
	case tcell.KeyEnter:
		if a.menuInput.String() == ":q" {
			a.page = "chat"
			a.closeSkills()
			a.menuInput.Set("")
			return
		}
		if len(a.choices) > 0 {
			a.choose()
		}
	default:
		input.EditKey(&a.menuInput, e)
	}
}
