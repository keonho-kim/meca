// Purpose: Fit resident memory, tokens, optional cost and throughput beside the activity indicator.
// Pattern: Terminal renderer.
// Usage: Every screen uses Header; status-only frames reuse it without rebuilding body layout.
// Related: internal/tui/view/chat.go, internal/tui/view/menu.go, internal/tui/view/files.go.
package view

import (
	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/locale"
)

type counter struct {
	text  string
	width int
	style tcell.Style
}

func metric(text string, color int) counter {
	return counter{text, uniseg.StringWidth(text), panelColor(color)}
}

func counterWidth(stats ...counter) int {
	n := 0
	for _, stat := range stats {
		if stat.width == 0 {
			continue
		}
		if n > 0 {
			n += 3
		}
		n += stat.width
	}
	return n
}

// Header keeps each metric intact when the terminal narrows. Header-only
// refreshes use the same projection and never touch the transcript.
func Header(screen tcell.Screen, title string, usage modelapi.TokenUsage, width int, a Activity) {
	l := a.Language
	label, style := a.Label(), panelColor(0).Bold(true)
	switch {
	case a.Compressing:
		style = panelColor(3).Bold(true)
	case title != "" && !a.Running:
		label = "◆ MECA  /  " + title
		if uniseg.StringWidth(label) > width/2 {
			label = "◆ " + title
		}
	case title != "":
		label += " · " + title
	case a.Swarm:
		style = swarmAccent
	case !a.Running:
		style = tcell.StyleDefault.Bold(true)
	}

	input := metric("Σ "+l.Format("%s %d", l.Text("INPUT"), usage.Input), 1)
	output := metric(l.Format("%s %d", l.Text("OUTPUT"), usage.Output), 2)
	memory := metric(a.MemoryUsage, 0)
	var window counter
	if c := a.LastContext; c != nil && c.Window > 0 {
		prefix := "CTX "
		if c.Source == "estimate" {
			prefix += "≈"
		}
		percent := l.Percent(float64(c.Input) / float64(c.Window))
		window = metric(prefix+percent, 0)
	}
	speed := metric(a.speedLabel(), 0)
	var cost counter
	if usage.Cost != nil {
		cost = metric(l.Charge(usage), 3)
	}

	available := width - uniseg.StringWidth(label) - 1
	if (a.Compressing || a.PreparingTool || a.Executing) && counterWidth(memory, window, input, output) > available {
		label = a.indicatorLabel()
		available = width - uniseg.StringWidth(label) - 1
	}
	if counterWidth(memory, window, input, output, cost, speed) > available {
		memory = counter{}
	}
	if counterWidth(window, input, output, cost, speed) > available && !a.Compressing {
		smallIn := metric("Σ↑"+compactTokens(l, usage.Input), 1)
		smallOut := metric("↓"+compactTokens(l, usage.Output), 2)
		if counterWidth(window, smallIn, smallOut, cost, speed) <= available || counterWidth(window, input, output, speed) > available {
			input, output = smallIn, smallOut
		}
	}
	if counterWidth(window, input, output, cost, speed) > available {
		cost = counter{}
	}
	if counterWidth(window, input, output, speed) > available {
		speed = counter{}
	}
	if counterWidth(window, input, output) > available && window.width > 0 {
		input, output = counter{}, counter{}
	}
	stats := [...]counter{memory, window, input, output, cost, speed}
	space := counterWidth(stats[:]...)
	if space > available {
		space = 0
	}
	x := width - space
	used := Text(screen, 0, 0, x, label, style)
	subtle := tcell.StyleDefault.Dim(true)
	screen.FillArea(used, 0, x-used, 1, ' ', tcell.StyleDefault)
	if used+5 < x {
		screen.FillArea(used+2, 0, x-used-4, 1, '─', subtle)
	}
	if space == 0 {
		return
	}
	for _, stat := range stats {
		if stat.width == 0 {
			continue
		}
		if x > width-space {
			x += Text(screen, x, 0, 3, " · ", subtle)
		}
		x += Text(screen, x, 0, stat.width, stat.text, stat.style)
	}
}

func compactTokens(l locale.Language, n int64) string {
	if n >= 1_000_000 {
		return l.Format("%.1fM", float64(n)/1_000_000)
	}
	if n >= 10_000 {
		return l.Format("%.1fK", float64(n)/1000)
	}
	return l.Format("%d", n)
}
