// Purpose: Render the active model or project in the fixed footer.
// Pattern: Presentation renderer.
// Usage: The session renderer supplies current values without sharing mutable task state.
// Related: internal/tui/session/render.go, internal/tui/locale/messages/en/menus.json, internal/tui/view/cells.go.
package view

import (
	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

type Status struct {
	Language locale.Language
	Value    string
	Label    string
	Notice   string
}

func statusLine(screen tcell.Screen, status Status, y, w int) {
	if status.Notice != "" {
		Text(screen, 0, y, w, status.Notice, panelColor(2).Bold(true))
		return
	}
	label := status.Value
	if label == "" {
		label = status.Language.Text("no-model")
	}
	x := 0
	if w >= 30 && status.Value != "" {
		key := status.Label
		if key == "" {
			key = "model"
		}
		x = Text(screen, 0, y, w, status.Language.Text(key)+"  ", tcell.StyleDefault.Dim(true))
	}
	Text(screen, x, y, w-x, modelLabel(label, w-x), panelColor(2).Bold(true))
}
