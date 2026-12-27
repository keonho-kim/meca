// Purpose: Show local activity time and the latest request for each conversation.
// Pattern: Responsive table rendered from the picker's visible slice.
// Usage: Startup reserves the keymap and passes the remaining viewport.
// Related: internal/tui/startup/resume.go, internal/tui/view/panels.go.
package view

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	"github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/tui/input"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/keonho-kim/meca/internal/tui/textlayout"
)

type StartupDisplay struct {
	Project, Status              string
	Rows                         []session.Conversation
	Selected, Offset, BranchBack int
	Search, Rename               *input.Editor
	All                          bool
}

func Startup(screen tcell.Screen, lang locale.Language, d StartupDisplay, width, height int) {
	screen.HideCursor()
	c := panel(screen, lang, width, height)
	title := "◆ MECA  /  " + lang.Text("Choose conversation")
	scope := lang.Text("This project")
	if d.All {
		scope = lang.Text("All projects")
	}
	tab := " " + scope + " "
	if c.width < uniseg.StringWidth(title+tab)+2 {
		title = "◆ MECA"
	}
	if c.width >= uniseg.StringWidth(title+tab)+2 {
		c.right(c.width, 0, tab, panelColor(0).Reverse(true).Bold(true))
	} else {
		title = "◆ " + scope
	}
	c.put(0, 0, c.width, title, tcell.StyleDefault.Bold(true))
	muted := tcell.StyleDefault.Dim(true)
	root := d.Project
	if d.Selected >= 0 && d.Selected < len(d.Rows) {
		root = d.Rows[d.Selected].DisplayRoot
	}
	if n := textlayout.Width(root); n > c.width && c.width > 1 {
		row := textlayout.Row{End: len(root)}
		root = "…" + root[row.Offset(root, n-c.width, true):]
	}
	switch {
	case d.Rename != nil:
		c.pickerField(lang.Text("Rename"), d.Rename)
	case d.Search != nil:
		c.pickerField(lang.Text("Search"), d.Search)
	default:
		c.put(0, 1, c.width, root, muted)
	}
	y := 2
	if d.Search == nil && d.Offset == 0 {
		active := d.Selected < 0
		choice(screen, c.left, min(y, max(0, height-1)), c.width, "+ "+lang.Text("New conversation"), active)
		y++
	}
	if len(d.Rows) == 0 {
		if d.Status != "" {
			c.put(0, y, c.width, d.Status, panelColor(4))
		} else if d.Search != nil {
			c.put(0, y, c.width, lang.Text("No matches"), muted)
		} else {
			c.put(2, y+1, c.width-2, lang.Text("No conversations here"), muted)
		}
		return
	}
	status := d.Status
	style := panelColor(4)
	if status == "" && d.BranchBack >= 0 {
		status = lang.Format("Branch depth", d.BranchBack)
		style = panelColor(3)
	}
	if status == "" && d.Selected >= 0 && d.Selected < len(d.Rows) {
		row := d.Rows[d.Selected]
		if row.Unavailable != "" {
			status = row.Unavailable
		} else if d.All && (d.Search != nil || d.Rename != nil) {
			status, style = root, panelColor(2)
		} else if row.Summary != "" && row.Summary != row.LastRequest {
			status = lang.Text("Conversation title") + "   " + strings.Join(strings.Fields(row.Summary), " ")
			style = muted
		}
	}
	bottom := height
	if height > y+1 {
		bottom--
		c.put(0, bottom, c.width, status, style)
	}
	if bottom <= y {
		if d.Selected < 0 {
			return
		}
		y = max(0, bottom-1)
	}
	dateWidth := 16
	if c.width < 46 {
		dateWidth = 11
	}
	if c.width < 30 {
		dateWidth = 5
	}
	if c.width < 17 {
		dateWidth = 0
	}
	request := 2
	if dateWidth > 0 {
		request += dateWidth + 2
	}
	end := c.width
	if d.All && c.width >= 54 {
		end -= min(28, c.width/4)
	}
	if bottom-y >= 3 {
		if height >= 12 && y == 3 {
			y++
		}
		c.column(2, y, dateWidth, lang.Text("Updated"), 1)
		c.column(request, y, end-request, lang.Text("Last request"), 0)
		if end < c.width {
			c.column(end+2, y, c.width-end-2, lang.Text("Project"), 2)
		}
		y++
	}
	start := max(0, min(len(d.Rows), d.Selected+1)-(bottom-y))
	for i := start; i < len(d.Rows) && y < bottom; i++ {
		c.conversationRow(d.Rows[i], y, i == d.Selected, dateWidth, request, end)
		y++
	}
}

func (c panelCanvas) pickerField(label string, e *input.Editor) {
	if c.height < 2 {
		return
	}
	x := min(uniseg.StringWidth(label)+2, c.width/2)
	c.put(0, 1, x-1, label, panelColor(1).Bold(true))
	InputAt(c.screen, e.FieldWindow(c.width-x, false), c.left+x, 1, c.width-x)
}

func (c panelCanvas) column(x, y, w int, label string, color int) {
	if w <= 0 {
		return
	}
	style := panelColor(color)
	c.put(x, y, w, label, style.Bold(true))
	used := uniseg.StringWidth(label) + 1
	if used < w {
		c.put(x+used, y, w-used, strings.Repeat("─", w-used), style.Dim(true))
	}
}

func (c panelCanvas) conversationRow(row session.Conversation, y int, active bool, dateWidth, request, end int) {
	if active {
		c.put(0, y, 2, "▸", panelColor(0).Bold(true))
	}
	if dateWidth > 0 {
		label := "—"
		if at, err := time.Parse(time.RFC3339Nano, row.Updated); err == nil && !at.IsZero() {
			layout := "2006-01-02 15:04"
			switch dateWidth {
			case 11:
				layout = "01-02 15:04"
			case 5:
				layout = "15:04"
			}
			label = at.Local().Format(layout)
		}
		c.put(2, y, dateWidth, label, panelColor(1).Bold(active).Reverse(active))
	}
	if row.Pinned {
		c.put(request, y, 2, "★", panelColor(3))
		request += 2
	}
	message := row.LastRequest
	if row.RequestImage {
		message = "[" + c.lang.Text("image attached") + "] " + message
	}
	if message == "" {
		message = strings.Join(strings.Fields(row.Summary), " ")
	}
	style := SelectionStyle(active)
	if message == "" {
		message = c.lang.Text("New conversation")
		style = style.Dim(!active)
	}
	if row.Unavailable != "" {
		message = c.lang.Text("unavailable")
		style = panelColor(4)
	}
	available := end - request
	if available > 1 && len(message) > available && uniseg.StringWidth(message) > available {
		available--
		c.put(request+available, y, 1, "…", style)
	}
	c.put(request, y, available, message, style)
	if end < c.width {
		c.put(end+2, y, c.width-end-2, filepath.Base(row.DisplayRoot), panelColor(2).Bold(active))
	}
}
