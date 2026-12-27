// Purpose: Present session metrics and execution choices using the usage dashboard palette.
// Pattern: Stateless width-aware terminal layouts.
// Usage: The session owns selection, scrolling and saving. Both panels leave the footer intact.
// Related: internal/tui/view/usage.go, internal/tui/session/config_view.go.
package view

import (
	"fmt"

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

type LanguagePicker struct {
	Choices        []locale.Choice
	Current, Draft int
	Message        string
}

// Reserve the language row above the scrollable metrics. Opening the picker
// leaves both the session and its manual scroll offset intact.
func (p LanguagePicker) draw(c panelCanvas, column int) int {
	title := c.lang.Text("language")
	saved := c.lang.Text(p.Choices[p.Current].Label)
	if p.Message != "" {
		c.put(0, 1, c.width, p.Message, panelColor(3).Bold(true))
	} else if p.Draft >= 0 {
		c.heading(1, "◆ "+title, 0)
	} else {
		cue := "Tab ›"
		if uniseg.StringWidth(title)+2 > column || column+uniseg.StringWidth(saved)+7 > c.width {
			column = 0
		} else {
			c.put(1, 1, column-2, title, tcell.StyleDefault.Bold(true))
		}
		c.put(column, 1, c.width-column-6, saved, panelColor(0).Bold(true))
		c.right(c.width, 1, cue, panelColor(1).Bold(true))
	}
	if p.Draft < 0 {
		return 2
	}
	count := min(len(p.Choices), max(1, c.height-2))
	first := min(max(0, p.Draft-count/2), len(p.Choices)-count)
	for i := first; i < first+count; i++ {
		entry := p.Choices[i]
		y := 2 + i - first
		text := c.lang.Text(entry.Label)
		style := tcell.StyleDefault
		if i == p.Draft {
			c.put(0, y, 2, "›", panelColor(0).Bold(true))
			style = panelColor(0).Bold(true).Reverse(true)
		}
		if i == p.Current {
			c.put(2, y, 2, "✓", panelColor(0))
		}
		c.put(4, y, c.width-4, text, style)
		if entry.Value != config.LanguageAuto && c.width > uniseg.StringWidth(text)+13 {
			c.right(c.width, y, string(entry.Value), tcell.StyleDefault.Dim(true))
		}
	}
	return min(c.height, 3+count)
}

func SessionPanel(screen tcell.Screen, l locale.Language, rows []Metric, selection LanguagePicker, offset, w, h int) (int, int) {
	c := panel(screen, l, w, h)
	col := min(23, max(6, c.width/3))
	first := selection.draw(c, col)
	page := max(1, h-first)
	offset = min(max(0, offset), max(0, len(rows)-page))
	title := "◆ MECA  /  " + l.Text("Session")
	c.put(0, 0, c.width, title, tcell.StyleDefault.Bold(true))
	if len(rows) > page && first < h && c.width > uniseg.StringWidth(title)+10 {
		c.right(c.width, 0, fmt.Sprintf("%d–%d / %d", offset+1, min(offset+page, len(rows)), len(rows)), panelColor(0))
	}
	color := 0
	for i, row := range rows {
		section := row.Value == ""
		if section {
			color++
		}
		y := first + i - offset
		if y < first || y >= h {
			continue
		}
		if section {
			c.heading(y, "◆ "+row.Label, color)
			continue
		}
		c.put(1, y, col-2, row.Label, tcell.StyleDefault.Dim(true))
		c.put(col, y, c.width-col, row.Value, panelColor(color).Bold(true))
		if row.Ratio > 0 {
			start := col + uniseg.StringWidth(row.Value) + 2
			c.meter(start, y, min(24, c.width-start), row.Ratio, color)
		}
	}
	return offset, page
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
		style := panelColor(int(mode)).Bold(true)
		marker := "  "
		if active {
			marker = "› "
		}
		c.put(0, y, 2, marker, style)
		c.put(2, y, 6, mode.String(), style.Reverse(active && !limit))
		if current == mode && width >= 18 {
			c.put(9, y, 2, "✓", panelColor(0))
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
	c.put(x, y, c.width-x, number, panelColor(2).Bold(true).Reverse(limit))
	if spaced {
		c.meter(x+6, y, min(config.MaxSwarmConcurrency, c.width-x-6), float64(value)/config.MaxSwarmConcurrency, 2)
	}
}
