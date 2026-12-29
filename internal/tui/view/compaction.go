// Purpose: Show active compaction without replacing dialogue or moving its scroll anchor.
// Pattern: Non-interactive terminal overlay.
// Usage: Paint after transcript content and on indicator ticks.
// Related: internal/tui/session/activity.go, internal/tui/view/activity.go.
package view

import (
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/rivo/uniseg"
)

func CompactionOverlay(s tcell.Screen, width, top, height int, lang locale.Language, dots int) {
	label := lang.Text("Context compaction")
	inner := max(26, uniseg.StringWidth(label)+6)
	if height < 5 || width < inner+6 {
		return
	}
	x, y := (width-inner-2)/2, top+(height-5)/2
	border := "+" + strings.Repeat("-", inner) + "+"
	dots = max(1, min(3, dots))
	glyph := "[ === ]  " + strings.Repeat(">", dots) + strings.Repeat(" ", 3-dots) + "  [ = ]"
	for i, text := range []string{border, "", glyph, label, border} {
		style := panelColor(0).Bold(true)
		if i != 0 && i != 4 {
			pad := inner - uniseg.StringWidth(text)
			text = "|" + strings.Repeat(" ", pad/2) + text + strings.Repeat(" ", pad-pad/2) + "|"
			if i == 3 {
				style = tcell.StyleDefault.Bold(true)
			}
		}
		Text(s, x, y+i, inner+2, text, style)
	}
}
