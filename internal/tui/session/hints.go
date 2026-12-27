// Purpose: Own command suggestion state and keyboard selection for input candidates.
// Pattern: Presentation state transitions.
// Usage: Refreshed after input edits; consumes selection keys before editor or submission handling.
// Related: internal/commands/catalog.go, internal/tui/session/keys.go, internal/tui/session/render_hints.go.
package session

import (
	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/commands"
)

func (a *app) closeCommandHints() {
	if a.skills.hintCancel != nil {
		a.skills.hintCancel()
		a.skills.hintCancel = nil
		a.skills.hintBusy = false
		a.skills.hintJob++
	}
	a.compose.paths = nil
	a.compose.commandOpen = false
	a.compose.commandHints = nil
	a.compose.commandIndex = 0
}
func (a *app) refreshHints() {
	a.closeCommandHints()
	if a.page != "chat" || a.paste || a.compose.queued.Edit != nil {
		return
	}
	query := a.compose.editor.Trigger()
	if query == "" {
		return
	}
	if query[0] == '!' {
		a.compose.commandOpen = true
		a.compose.commandHints = commands.Suggestions(query, a.language.Text)
		return
	}
	a.requestMentionHints(query)
	a.compose.commandOpen = a.skills.hintBusy
}
func (a *app) hintKey(e *tcell.EventKey) bool {
	if a.paste || e.Key() == tcell.KeyEnter && e.Modifiers()&tcell.ModShift != 0 {
		return false
	}
	if a.compose.commandOpen {
		switch e.Key() {
		case tcell.KeyUp:
			a.compose.commandIndex = max(0, a.compose.commandIndex-1)
		case tcell.KeyDown:
			a.compose.commandIndex = min(max(0, len(a.compose.commandHints)-1), a.compose.commandIndex+1)
		case tcell.KeyEscape:
			a.closeCommandHints()
		case tcell.KeyEnter, tcell.KeyTab:
			if len(a.compose.commandHints) > 0 {
				name := a.compose.commandHints[a.compose.commandIndex].Name
				if name[0] != '!' {
					query := a.compose.editor.Trigger()
					if name[0] == '@' {
						name = a.compose.paths[a.compose.commandIndex].Markdown()
					}
					if query != "" {
						a.compose.editor.Complete(query, name+" ")
					}
					a.closeCommandHints()
					return true
				}
				a.compose.editor.Set(name)
				a.closeCommandHints()
				if e.Key() == tcell.KeyEnter {
					a.submit()
				}
			}
		default:
			return false
		}
		return true
	}

	return false
}
