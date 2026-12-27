// Purpose: Lay out model settings, selection and confirmation as one responsive dashboard.
// Pattern: Stateless terminal projection of a localized draft.
// Usage: The model renderer uses the returned editor row for selection and mouse input.
// Related: internal/tui/session/render_model.go, internal/tui/settings/model/display.go, internal/tui/view/panels.go.
package view

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	"github.com/keonho-kim/meca/internal/tui/input"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

type SettingRow struct {
	Section, Label, Value, Hint string
	Values                      []string
	Selected                    int
}

type SettingsDisplay struct {
	Language                                   locale.Language
	Subject, Annotation, Budget, Vision, Price string
	Rows                                       []SettingRow
	Selected                                   int
	Field                                      *input.Window
	Candidates                                 Candidates
	Details                                    []string
	DetailsOffset                              int
	Status, Command                            string
	Confirm                                    bool
}

// SettingsField gives editing, painting and mouse selection the same coordinates.
func SettingsField(w int) (x, width int) {
	pad := panelInset(w)
	x = pad + min(26, max(7, (w*2+4)/5))
	return x, max(1, w-pad-x)
}

// SettingsDetails returns the visible detail window under the title and section.
func SettingsDetails(w, h int) (width, rows int) {
	return max(1, w-2*panelInset(w)), max(1, h-3)
}

func Settings(screen tcell.Screen, d SettingsDisplay, w, h int) int {
	c := panel(screen, d.Language, w, h)
	if h < 4 {
		c.put(0, 0, c.width, c.lang.Text("Resize terminal"), tcell.StyleDefault)
		return -1
	}
	c.modelTitle(d)
	if len(d.Details) > 0 && !d.Confirm {
		c.heading(2, "◆ "+c.lang.Text("Model information"), 2)
		_, page := SettingsDetails(w, h)
		for i, s := range d.Details[:min(len(d.Details), page)] {
			c.put(0, i+3, c.width, s, tcell.StyleDefault)
		}
		return -1
	}

	end := h - 1
	if d.Confirm {
		c.put(0, end, c.width, c.lang.Text("Save current settings?"), panelColor(3).Bold(true))
	} else if d.Command != "" {
		c.put(0, end, c.width, "> "+d.Command, tcell.StyleDefault)
	} else if d.Status != "" {
		c.put(0, end, c.width, d.Status, panelColor(3))
	}
	y := 2
	if c.width >= 46 && h >= 20 {
		c.modelMetrics(d)
		y = 5
	}
	// On short screens collapse headings before hiding controls. Reserve at
	// least one inline result whenever the selected field has suggestions.
	room := end - y
	col, width := SettingsField(w)
	x := col - c.left
	// On compact screens the provider list may use the idle status line.
	available := room
	if d.Selected == 0 && d.Status == "" && d.Command == "" {
		available++
	}
	grid := c.providers(d, x, available)
	room -= max(0, grid.rows-1)
	headings := room >= len(d.Rows)+3
	spaced := room >= len(d.Rows)+5
	// Opening model suggestions must not change the grid or section spacing.
	if d.Candidates.Open && room > 1 {
		room--
	}
	first := max(0, d.Selected-max(room, 1)+1)
	if d.Confirm {
		first = max(0, len(d.Rows)-room)
	}
	fieldY, section := -1, -1
	for i, row := range d.Rows {
		if row.Section != "" {
			section++
			if headings {
				if spaced && section > 0 {
					y++
				}
				c.heading(y, "◆ "+row.Section, section)
				y++
			}
		}
		if i < first {
			continue
		}
		if y >= end {
			break
		}
		active := i == d.Selected && !d.Confirm
		style := tcell.StyleDefault.Dim(true)
		if active {
			style = panelColor(0).Bold(true)
			if i != 0 || grid.x > 0 {
				c.put(0, y, 2, "▸", style)
			}
		}
		if i == 0 && grid.rows > 0 {
			if grid.x > 0 {
				c.put(2, y, x-3, row.Label, style)
			}
			grid.draw(c, row, y, active)
			y += grid.rows
			continue
		}
		c.put(2, y, x-3, row.Label, style)
		if active && d.Field != nil {
			fieldY = y
			InputAt(screen, *d.Field, col, y, width)
		} else {
			c.settingValue(row, x, y, width, active, d.Confirm)
		}
		y++
		if active && d.Candidates.Open {
			y += c.modelChoices(d.Candidates, x, y, end)
		}
	}
	return fieldY
}

func (c panelCanvas) modelTitle(d SettingsDisplay) {
	title := c.lang.Text("Model settings")
	if c.width >= 34 {
		title = "◆ MECA  /  " + title
	} else if !d.Confirm && d.Selected >= 0 && d.Selected < len(d.Rows) {
		// A full label above the editor distinguishes controls whose names
		// begin alike when the left column is only a few cells wide.
		title = d.Rows[d.Selected].Label
	}
	badge := fmt.Sprintf("%d / %d", d.Selected+1, len(d.Rows))
	ink := panelColor(0)
	switch {
	case d.Confirm:
		badge = " " + c.lang.Text("Review save") + " "
		ink = panelColor(3).Reverse(true).Bold(true)
	case d.Selected == 0 && len(d.Rows) > 0:
		badge = fmt.Sprintf("←/→ %d/%d", d.Rows[0].Selected+1, len(d.Rows[0].Values))
	case len(d.Details) > 0:
		total := d.DetailsOffset + len(d.Details)
		badge = fmt.Sprintf("%d–%d / %d", d.DetailsOffset+1, min(total, d.DetailsOffset+c.height-3), total)
	}
	if uniseg.StringWidth(title+badge)+1 <= c.width {
		c.right(c.width, 0, badge, ink)
	}
	c.put(0, 0, c.width, title, tcell.StyleDefault.Bold(true))
	c.put(0, 1, c.width, modelLabel(d.Subject, c.width), panelColor(0).Bold(true))
	if d.Annotation != "" {
		x := uniseg.StringWidth(d.Subject) + 2
		c.put(x, 1, c.width-x, d.Annotation, tcell.StyleDefault.Dim(true))
	} else if d.Price != "" && (c.width < 72 || c.height < 20) && uniseg.StringWidth(d.Subject+d.Price)+2 <= c.width {
		c.right(c.width, 1, d.Price, panelColor(3))
	}
}

func (c panelCanvas) modelMetrics(d SettingsDisplay) {
	width := c.width / 2
	if d.Price != "" && c.width >= 72 {
		c.card(width, c.width-width, 3, "Input / Output · USD per 1M tokens", d.Price)
		width /= 2
	}
	c.card(0, width-2, 1, "Context budget", d.Budget)
	c.card(width, width-2, 2, "Image input", d.Vision)
}

func (c panelCanvas) settingValue(row SettingRow, x, y, width int, active, confirm bool) {
	style := tcell.StyleDefault
	if active {
		style = style.Bold(true)
	}
	if len(row.Values) == 0 {
		value := row.Value
		if value == "" {
			value = "—"
			style = style.Dim(true)
		}
		c.put(x, y, width, modelLabel(value, width), style)
		return
	}
	if row.Selected < 0 || row.Selected >= len(row.Values) {
		return
	}
	// Keep the chosen value whole when a single-line control overflows.
	span := -2
	for _, v := range row.Values {
		span += uniseg.StringWidth(v) + 2
	}
	if confirm || span > width {
		value := row.Values[row.Selected]
		if !confirm && width >= uniseg.StringWidth(value)+4 {
			value = "‹ " + value + " ›"
		}
		c.put(x, y, width, value, panelColor(0).Bold(true))
		if !confirm && active {
			count := fmt.Sprintf("%d / %d", row.Selected+1, len(row.Values))
			if uniseg.StringWidth(value+count)+1 <= width {
				c.right(x+width, y, count, tcell.StyleDefault.Dim(true))
			}
		}
		return
	}
	end := x + width
	for i, v := range row.Values {
		ink := tcell.StyleDefault.Dim(true)
		if i == row.Selected {
			ink = panelColor(0).Bold(true).Underline(true)
		}
		c.put(x, y, end-x, v, ink)
		x += uniseg.StringWidth(v) + 2
	}
	c.put(x, y, end-x, row.Hint, tcell.StyleDefault.Dim(true))
}

func (c panelCanvas) modelChoices(list Candidates, x, y, end int) int {
	start := y
	if c.width-x < 44 {
		x = 0
	}
	width := c.width - x
	if end-y >= 3 {
		position := fmt.Sprintf("%d / %d", list.Selected+1, len(list.Labels))
		if len(list.Labels) == 0 {
			position = ""
		}
		title := c.lang.Text("model")
		if list.Detail != nil {
			prices := c.lang.Text("Input / Output · USD per 1M tokens")
			if width >= uniseg.StringWidth(prices+position)+1 {
				title = prices
			}
		}
		c.put(x, y, width-uniseg.StringWidth(position)-1, title, panelColor(1))
		c.right(c.width, y, position, panelColor(1))
		y++
	}
	if width < 36 {
		list.Detail = nil
	}
	return y - start + candidatesAt(c.screen, list, c.left+x, y, width, end)
}
