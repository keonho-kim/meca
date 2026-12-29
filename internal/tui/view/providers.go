// Purpose: Keep the model provider catalog discoverable at terminal widths.
// Pattern: Row-major grid measured from the actual provider labels.
// Usage: Settings reserves the grid height before placing the other fields.
// Related: internal/tui/view/settings.go, internal/tui/settings/model/display.go.
package view

import (
	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"
)

type providerGrid struct {
	x, rows int
	columns []int
}

// Layout follows the order used by Left and Right. Measure each column
// independently so a long name doesn't force every column to be wide.
func (c panelCanvas) providers(d SettingsDisplay, x, room int) providerGrid {
	if d.Confirm || len(d.Rows) == 0 || room < 1 {
		return providerGrid{}
	}
	return c.choiceGrid(d.Rows[0].Values, x, room, d.Selected == 0, len(d.Rows))
}

func (c panelCanvas) choiceGrid(values []string, x, room int, active bool, fields int) providerGrid {
	if len(values) == 0 {
		return providerGrid{}
	}
	x = max(0, x-2)
	if active && c.width < 34 {
		x = 0
	}
	width := c.width - x
	// A check mark and a space precede each value, with one gap between columns.
	space := make([]int, 2*len(values))
	sizes, cols := space[:len(values)], space[len(values):]
	for i, v := range values {
		sizes[i] = uniseg.StringWidth(v) + 3
	}
	for rows := 1; rows <= len(values); rows++ {
		n := (len(values) + rows - 1) / rows
		cols = cols[:n]
		clear(cols)
		total := 0
		for i, size := range sizes {
			j := i % n
			if size > cols[j] {
				total += size - cols[j]
				cols[j] = size
			}
		}
		if total-1 > width && n > 1 {
			continue
		}
		// When space is tight, prioritize the newly focused field.
		if !active && rows-1+fields > room {
			return providerGrid{}
		}
		return providerGrid{x, min(rows, room), cols}
	}
	return providerGrid{}
}

func (g providerGrid) draw(c panelCanvas, row SettingRow, y int, active bool) {
	n := len(g.columns)
	first := max(0, row.Selected/n-g.rows+1)
	for r := range g.rows {
		x := g.x
		for j, col := range g.columns {
			i := (r+first)*n + j
			if i >= len(row.Values) {
				return
			}
			style := tcell.StyleDefault
			if i == row.Selected {
				style = panelColor(0).Bold(true).Reverse(active)
				c.put(x, y+r, 2, "✓ ", style)
			}
			c.put(x+2, y+r, col-2, modelLabel(row.Values[i], c.width-x-2), style)
			x += col
		}
	}
}
