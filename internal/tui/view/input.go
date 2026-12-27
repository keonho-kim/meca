// Purpose: Render editable text, blue display-only attachment tokens and the terminal cursor.
// Pattern: Presentation renderer.
// Usage: Chat and files use Input; setting values use InputAt with their column offset.
// Related: internal/tui/input/layout.go, internal/tui/view/cells.go.
package view

import (
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/keonho-kim/meca/internal/tui/input"
)

func Input(screen tcell.Screen, window input.Window, y, width int) {
	InputAt(screen, window, 0, y, width)
	if len(window.Rows) > 0 && window.Rows[0].Start == 0 && window.PrefixBytes >= 2 {
		Text(screen, 0, y, min(width, 2), window.Source[:2], panelColor(0).Bold(true))
	}
}

func InputAt(screen tcell.Screen, window input.Window, x, y, width int) {
	if width <= 0 {
		return
	}
	for row, line := range window.Rows {
		Text(screen, x, y+row, width, line.Text, tcell.StyleDefault)
		start, end := max(line.Start, 2), min(line.End, window.PrefixBytes)
		if start < end {
			column := line.Column(window.Source, start)
			Text(screen, x+column, y+row, width-column, window.Source[start:end], tcell.StyleDefault.Foreground(color.DodgerBlue))
		}
	}
	screen.ShowCursor(x+min(width-1, window.CursorX), y+window.CursorRow)
}
