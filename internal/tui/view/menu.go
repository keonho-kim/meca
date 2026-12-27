// Purpose: Align skill lists, MCP actions and confirmations in a common panel.
// Pattern: Bounded menu window with optional metadata and inline input.
// Usage: Session supplies only visible rows and absolute selection coordinates.
// Related: internal/tui/session/render_menu.go, internal/tui/session/mcp_view.go, internal/tui/view/panels.go.
package view

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/tui/input"
	"github.com/keonho-kim/meca/internal/tui/textlayout"
)

type MenuRow struct{ Label, Value, Badge string }

type MenuDisplay struct {
	Activity                     Activity
	Usage                        modelapi.TokenUsage
	Title, Status, Command, Note string
	Rows                         []MenuRow
	Offset, Selected, Total      int
	Preview                      []PreviewLine
	Editor                       *input.Editor
	Secret                       bool
}

// MenuRows keeps a selected item visible even when only two body lines fit.
func MenuRows(h int) int { return max(1, h-3) }

func (d MenuDisplay) Visible(w, h int) int {
	if d.Note == "" {
		return MenuRows(h)
	}
	width := w - 2*panelInset(w)
	count := 0
	for range textlayout.Rows(d.Note, width) {
		count++
	}
	return max(1, MenuRows(h)-count)
}

func Menu(screen tcell.Screen, d MenuDisplay, w, h int) {
	Header(screen, d.Title, d.Usage, w, d.Activity)
	if h < 2 {
		return
	}
	c := panel(screen, d.Activity.Language, w, h)
	y := 1
	if h >= 4 {
		limit := c.width
		if d.Total > 1 {
			pos := fmt.Sprintf("%d / %d", d.Selected+1, d.Total)
			if len(d.Preview) > 1 {
				pos = fmt.Sprintf("%d–%d / %d", d.Selected+1, d.Selected+len(d.Preview), d.Total)
			}
			c.right(c.width, y, pos, panelColor(1))
			limit -= uniseg.StringWidth(pos) + 1
		}
		if limit > 0 {
			screen.FillArea(c.left, y, limit, 1, '─', panelColor(0).Dim(true))
		}
		y++
	}
	if d.Preview != nil {
		for i, line := range d.Preview {
			Text(screen, 0, y+i, w, line.Text, tcell.StyleDefault)
		}
	} else {
		column := 0
		for _, row := range d.Rows {
			if row.Value != "" {
				column = max(column, min(c.width/2, uniseg.StringWidth(row.Label)+4))
			}
		}
		for i, row := range d.Rows {
			active := i+d.Offset == d.Selected
			ink := tcell.StyleDefault
			if active {
				ink = panelColor(0).Bold(true)
				c.put(0, y+i, 2, "› ", ink)
			}
			right := c.width
			if bw := uniseg.StringWidth(row.Badge); bw > 0 && right >= bw+18 && (!active || d.Editor == nil) {
				c.right(right, y+i, row.Badge, panelColor(2))
				right -= bw + 2
			}
			if active && d.Editor != nil {
				x := column
				if x == 0 {
					x = min(c.width/2, uniseg.StringWidth(row.Label)+4)
				}
				if c.width < 24 {
					x = 0
				}
				c.put(2, y+i, x-3, row.Label, ink)
				MenuInput(screen, d.Editor, d.Secret, c.left+x, y+i, c.width-x)
				continue
			}
			if row.Value != "" && right >= 14 {
				x := min(column, right-6)
				c.put(2, y+i, x-3, row.Label, ink)
				c.put(x, y+i, right-x, row.Value, tcell.StyleDefault.Dim(!active))
			} else {
				c.put(2, y+i, right-2, row.Label, ink)
			}
		}
	}
	if d.Note != "" {
		line := y + len(d.Rows) + 1
		for row := range textlayout.Rows(d.Note, c.width) {
			if line >= h {
				break
			}
			c.put(0, line, c.width, row.Text, panelColor(3))
			line++
		}
	}
	if h < 3 {
		return
	}
	if strings.HasPrefix(d.Command, "!") || strings.HasPrefix(d.Command, ":") {
		c.put(0, h-1, c.width, "> "+d.Command, panelColor(1))
	} else if d.Status != "" {
		c.put(0, h-1, c.width, d.Status, panelColor(3))
	}
}

// MenuInput never hands a secret to the text renderer.
func MenuInput(screen tcell.Screen, editor *input.Editor, secret bool, x, y, width int) {
	if secret {
		Text(screen, x, y, width, "> "+strings.Repeat("•", min(editor.Len(), max(0, width-2))), panelColor(3))
		screen.ShowCursor(x+min(width-1, 2+editor.Cursor), y)
		return
	}
	InputAt(screen, editor.Window(width, 1), x, y, width)
}
