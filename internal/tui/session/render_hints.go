// Purpose: Project command suggestions into sanitized candidate labels.
// Pattern: Presentation projection.
// Usage: Chat layout supplies candidates to view.Chat.
// Related: internal/tui/session/hints.go, internal/tui/session/keys.go, internal/tui/view/candidates.go.
package session

import (
	"github.com/keonho-kim/meca/internal/tui/view"
)

func (a *app) candidates() view.Completions {
	return view.Completions{Language: a.language, Open: a.compose.commandOpen, Busy: a.skills.hintBusy, Items: a.compose.commandHints, Selected: a.compose.commandIndex}
}
