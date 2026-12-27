// Purpose: Share focus cues and accessible file-change colors across terminal surfaces.
// Pattern: Pure Function.
// Usage: Candidate lists and menus share selection weights; file previews and tool results share diff colors.
// Related: internal/tui/view/chat.go, internal/tui/view/menu.go, internal/tui/startup/resume.go.
package view

import "github.com/gdamore/tcell/v3"

func SelectionStyle(selected bool) tcell.Style {
	if selected {
		return panelColor(0).Bold(true)
	}
	return tcell.StyleDefault
}

func ChangeStyle(change byte) tcell.Style {
	style := tcell.StyleDefault.Foreground(tcell.NewHexColor(0xe6edf3))
	switch change {
	case '+':
		return style.Background(tcell.NewHexColor(0x14532d))
	case '-':
		return style.Background(tcell.NewHexColor(0x6b2230))
	default:
		return tcell.StyleDefault
	}
}

// Choice marks keyboard focus independently of terminal color support.
func choice(screen tcell.Screen, x, y, width int, value string, selected bool) {
	if width >= 12 {
		if selected {
			Text(screen, x, y, 2, "▸ ", SelectionStyle(true))
		}
		x += 2
		width -= 2
	}
	Text(screen, x, y, width, value, SelectionStyle(selected))
}
