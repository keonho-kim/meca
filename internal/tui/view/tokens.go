// Purpose: Fit resident memory, tokens, optional cost and throughput beside the activity indicator.
// Pattern: Terminal renderer.
// Usage: Every screen uses Header; status-only frames reuse it without rebuilding body layout.
// Related: internal/tui/view/chat.go, internal/tui/view/menu.go, internal/tui/view/files.go.
package view

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
)

// Header replaces the top row, retaining unchanged cells and clearing only unused padding.
func Header(screen tcell.Screen, title string, usage modelapi.TokenUsage, width int, activity Activity) {
	tokens := activity.Language.Format("%s %d · %s %d", activity.Language.Text("INPUT"), usage.Input, activity.Language.Text("OUTPUT"), usage.Output)
	rate := activity.speedLabel()
	label := activity.Label()
	withMemory := tokens
	if activity.MemoryUsage != "" {
		withMemory = activity.MemoryUsage + " · " + tokens
	}
	if activity.Compressing && uniseg.StringWidth(label+withMemory)+1 > width {
		label = activity.indicatorLabel()
	}
	if activity.Compressing && uniseg.StringWidth(label+tokens)+1 > width {
		used := Text(screen, 0, 0, width, label, tcell.StyleDefault.Bold(true))
		screen.FillArea(used, 0, width-used, 1, ' ', tcell.StyleDefault)
		return
	}
	cost := ""
	if usage.Cost != nil {
		cost = " · " + activity.Language.Charge(usage)
	}
	fits := func(v string) bool { return uniseg.StringWidth(label+v)+1 <= width }
	switch {
	case fits(withMemory + cost + rate):
		tokens = withMemory + cost + rate
	case fits(tokens + cost + rate):
		tokens += cost + rate
	case rate != "" || cost != "":
		compact := fmt.Sprintf("↑%s ↓%s", compactTokens(usage.Input), compactTokens(usage.Output))
		if fits(compact + cost + rate) {
			tokens = compact + cost + rate
		} else if rate != "" && fits(tokens+rate) {
			tokens += rate
		} else if rate != "" && fits(compact+rate) {
			tokens = compact + rate
		} else if fits(compact) {
			tokens = compact
		}
	case fits(withMemory):
		tokens = withMemory
	}
	if title != "" && !activity.Compressing {
		label += " · " + title
	}
	style := tcell.StyleDefault.Dim(true)
	if activity.Running {
		style = usageColor(0).Bold(true)
	}
	if activity.Compressing {
		style = usageColor(3).Bold(true)
	}
	if activity.Swarm {
		style = swarmAccent
		if uniseg.StringWidth(label+tokens)+1 > width {
			tokens = ""
		}
	}
	x := width - uniseg.StringWidth(tokens)
	if x < 0 {
		used := Text(screen, 0, 0, width, label, tcell.StyleDefault)
		screen.FillArea(used, 0, width-used, 1, ' ', tcell.StyleDefault)
		return
	}
	used := Text(screen, 0, 0, max(0, x-1), label, style)
	screen.FillArea(used, 0, x-used, 1, ' ', tcell.StyleDefault)
	if used+5 < x && !activity.Compressing {
		screen.FillArea(used+2, 0, x-used-4, 1, '─', tcell.StyleDefault.Dim(true))
	}
	Text(screen, x, 0, width-x, tokens, tcell.StyleDefault)
}

func compactTokens(n int64) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	}
	if n >= 10_000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000)
	}
	return fmt.Sprint(n)
}
