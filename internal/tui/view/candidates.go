// Purpose: Render visible composer suggestions and model ID candidates.
// Pattern: Terminal renderer.
// Usage: Chat and settings render candidate labels at their input column.
// Related: internal/tui/session/render_hints.go, internal/tui/view/chat.go, internal/tui/view/settings.go.
package view

import (
	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	"github.com/keonho-kim/meca/internal/commands"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/keonho-kim/meca/internal/tui/textlayout"
)

const MaxCandidateRows = 7

type Candidates struct {
	Language locale.Language
	Open     bool
	Labels   []string
	Selected int
	Redact   func(string) string
	Detail   func(string) string
}

// Completions borrows the event loop's results for one frame. Only visible
// labels are measured, even when the search returned a long list of paths.
type Completions struct {
	Language   locale.Language
	Items      []commands.Suggestion
	Selected   int
	Open, Busy bool
}

func (d Completions) title() string {
	key := "Commands"
	if len(d.Items) > 0 && len(d.Items[0].Name) > 0 {
		switch d.Items[0].Name[0] {
		case '@':
			key = "Browse files"
		case '$':
			key = "Skills"
		}
	}
	return d.Language.Text(key)
}

func (d Completions) draw(screen tcell.Screen, y, width, end int) {
	if !d.Open || end <= y {
		return
	}
	if d.Busy || len(d.Items) == 0 {
		label := "No matches"
		if d.Busy {
			label = "Loading…"
		}
		Text(screen, 2, y, width-2, d.Language.Text(label), tcell.StyleDefault.Dim(true))
		return
	}
	start := max(0, d.Selected-(end-y)+1)
	rows := d.Items[start:min(len(d.Items), start+end-y)]
	col := 0
	for _, item := range rows {
		if item.Description != "" {
			col = max(col, uniseg.StringWidth(item.Name)+4)
		}
	}
	col = min(max(13, col), width/2)
	for i, item := range rows {
		selected := i+start == d.Selected
		limit := width
		if col > 0 && width >= 26 && uniseg.StringWidth(item.Name)+3 <= col {
			limit = col - 1
			Text(screen, col, y+i, width-col, item.Description, tcell.StyleDefault.Dim(!selected))
		}
		choice(screen, 0, y+i, limit, item.Name, selected)
	}
}

func candidatesAt(screen tcell.Screen, display Candidates, x, y, width, height int) int {
	if !display.Open {
		return 0
	}
	count := min(MaxCandidateRows, max(0, height-y))
	if count == 0 {
		return 0
	}
	if len(display.Labels) == 0 {
		Text(screen, x, y, width, display.Language.Text("No matches"), tcell.StyleDefault.Dim(true))
		return 1
	}
	start := max(0, display.Selected-count+1)
	for i := start; i < min(len(display.Labels), start+count); i++ {
		label, available, style := display.Labels[i], width, SelectionStyle(i == display.Selected)
		if display.Detail != nil {
			detail := display.Detail(label)
			size := uniseg.StringWidth(detail)
			if size > 0 && width >= size+8 {
				available -= size + 1
				Text(screen, x+width-size, y, size, detail, style)
			}
		}
		if display.Redact != nil {
			label = display.Redact(label)
		}
		choice(screen, x, y, available, modelLabel(label, available-2), i == display.Selected)
		y++
	}
	return max(0, min(len(display.Labels)-start, count))
}

// Distinct serving IDs often differ only by a version or a routing suffix.
// Truncate the middle for display only. Enter still applies the original ID.
func modelLabel(value string, width int) string {
	n := textlayout.Width(value)
	if n <= width || width < 4 {
		return value
	}
	row := textlayout.Row{End: len(value)}
	left := width / 3
	i := row.Offset(value, left, false)
	j := row.Offset(value, n-width+left, true)
	return value[:i] + "…" + value[j:]
}
