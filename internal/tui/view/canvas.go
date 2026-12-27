// Purpose: Align terminal panels, metric cards, headings and proportional gauges.
// Pattern: Bounded cell drawing shared by dashboard and conversation renderers.
// Usage: Create a panel for the body, or a canvas over a fixed inset.
// Related: internal/tui/view/cells.go, internal/tui/view/usage.go, internal/tui/view/settings.go.
package view

import (
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	"github.com/keonho-kim/meca/internal/tui/locale"
)

func panelInset(width int) int { return min(3, width/36) }

var panelPalette = [...]int32{0x22b8a5, 0x6297ed, 0xb087ed, 0xe4a443, 0xe07595}

type panelCanvas struct {
	screen              tcell.Screen
	lang                locale.Language
	left, width, height int
}

func panelColor(i int) tcell.Style {
	return tcell.StyleDefault.Foreground(tcell.NewHexColor(panelPalette[i%len(panelPalette)]))
}

func (c panelCanvas) put(x, y, w int, s string, style tcell.Style) {
	if y >= 0 && y < c.height && x >= 0 && x < c.width && w > 0 {
		Text(c.screen, c.left+x, y, min(w, c.width-x), s, style)
	}
}

func (c panelCanvas) right(end, y int, s string, style tcell.Style) {
	w := uniseg.StringWidth(s)
	c.put(end-w, y, w, s, style)
}

func panel(screen tcell.Screen, l locale.Language, w, h int) panelCanvas {
	pad := panelInset(w)
	return panelCanvas{screen, l, pad, w - 2*pad, h}
}

func (c panelCanvas) heading(y int, title string, color int) {
	style := panelColor(color)
	c.put(0, y, c.width, title, style.Bold(true))
	x := uniseg.StringWidth(title) + 2
	if x < c.width {
		c.put(x, y, c.width-x, strings.Repeat("─", c.width-x), style.Dim(true))
	}
}

func (c panelCanvas) meter(x, y, n int, fraction float64, color int) {
	if n < 4 {
		return
	}
	fill := min(n, max(0, int(float64(n)*fraction+0.5)))
	c.put(x, y, n, strings.Repeat("━", fill), panelColor(color))
	c.put(x+fill, y, n-fill, strings.Repeat("─", n-fill), tcell.StyleDefault.Dim(true))
}

func (c panelCanvas) card(x, width, color int, label, value string) {
	ink := panelColor(color)
	c.put(x, 2, width, c.lang.Text(label), tcell.StyleDefault.Dim(true))
	c.put(x, 3, width, value, ink.Bold(true))
	c.put(x, 4, width, strings.Repeat("━", width), ink.Dim(true))
}
