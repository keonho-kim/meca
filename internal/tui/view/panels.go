// Purpose: Present session metrics and execution choices using the usage dashboard palette.
// Pattern: Stateless width-aware terminal layouts.
// Usage: The session owns selection, scrolling and saving. Both panels leave the footer intact.
// Related: internal/tui/view/usage.go, internal/tui/session/config_view.go.
package view

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/rivo/uniseg"
)

type Metric struct {
	Label, Value string
	Ratio        float64
}

func panel(screen tcell.Screen, l locale.Language, w, h int) usageCanvas {
	pad := min(3, w/36)
	return usageCanvas{screen, l, pad, w - 2*pad, h}
}

func (c usageCanvas) heading(y int, title string, color int) {
	style := usageColor(color)
	c.put(0, y, c.width, title, style.Bold(true))
	x := uniseg.StringWidth(title) + 2
	if x < c.width {
		c.put(x, y, c.width-x, strings.Repeat("─", c.width-x), style.Dim(true))
	}
}
func (c usageCanvas) meter(x, y, n int, fraction float64, color int) {
	if n < 4 {
		return
	}
	fill := min(n, max(0, int(float64(n)*fraction+0.5)))
	c.put(x, y, n, strings.Repeat("━", fill), usageColor(color))
	c.put(x+fill, y, n-fill, strings.Repeat("─", n-fill), tcell.StyleDefault.Dim(true))
}

func SessionPanel(screen tcell.Screen, l locale.Language, rows []Metric, offset, w, h int) {
	c := panel(screen, l, w, h)
	title := "◆ MECA  /  " + l.Text("Session")
	c.put(0, 0, c.width, title, tcell.StyleDefault.Bold(true))
	if len(rows) > h-1 && c.width > uniseg.StringWidth(title)+10 {
		c.right(c.width, 0, fmt.Sprintf("%d–%d / %d", offset+1, min(offset+h-1, len(rows)), len(rows)), usageColor(0))
	}
	color := 0
	col := min(23, max(6, c.width/3))
	for i, row := range rows {
		section := row.Value == ""
		if section {
			color++
		}
		y := 1 + i - offset
		if y < 1 || y >= h {
			continue
		}
		if section {
			c.heading(y, "◆ "+row.Label, color)
			continue
		}
		c.put(1, y, col-2, row.Label, tcell.StyleDefault.Dim(true))
		c.put(col, y, c.width-col, row.Value, usageColor(color).Bold(true))
		if row.Ratio > 0 {
			start := col + uniseg.StringWidth(row.Value) + 2
			c.meter(start, y, min(24, c.width-start), row.Ratio, color)
		}
	}
}

func ModePanel(screen tcell.Screen, l locale.Language, title string, current, selected work.Mode, limit bool, value, width, height int) {
	c := panel(screen, l, width, height)
	start := 0
	if height >= 4 {
		c.heading(0, "◆ MECA  /  "+title, 0)
		start = 1
	}
	spaced := height >= 10 && width >= 40
	if spaced {
		start = 2
	}
	descriptions := [...]string{"One agent", "Equal peers", "Parallel assignments"}
	for mode := work.Single; mode <= work.Swarm; mode++ {
		y := start + int(mode)
		if spaced {
			y += int(mode)
		}
		active := selected == mode
		style := usageColor(int(mode)).Bold(true)
		marker := "  "
		if active {
			marker = "› "
		}
		c.put(0, y, 2, marker, style)
		c.put(2, y, 6, mode.String(), style.Reverse(active && !limit))
		if current == mode && width >= 18 {
			c.put(9, y, 2, "✓", usageColor(0))
		}
		if width >= 40 {
			c.put(12, y, c.width-12, l.Text(descriptions[mode]), tcell.StyleDefault.Dim(!active))
		}
	}
	if selected != work.Swarm {
		return
	}
	y := start + 2
	x := 8
	if spaced {
		y += 4
		x = 2
	} else if height > y+1 {
		y++
		x = 0
	}
	number := fmt.Sprintf("↕ %d", value)
	label := l.Text("Swarm limit")
	if c.width-x >= uniseg.StringWidth(label+number)+3 {
		c.put(x, y, c.width-x, label, tcell.StyleDefault.Bold(limit))
		x += uniseg.StringWidth(label) + 2
	}
	c.put(x, y, c.width-x, number, usageColor(2).Bold(true).Reverse(limit))
	if spaced {
		c.meter(x+6, y, min(config.MaxSwarmConcurrency, c.width-x-6), float64(value)/config.MaxSwarmConcurrency, 2)
	}
}
