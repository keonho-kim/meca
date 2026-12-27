// Purpose: Show entry points on a blank conversation and orient the active composer.
// Pattern: Responsive rendering within the free transcript and existing divider row.
// Usage: Chat supplies display-only values, leaving scroll and copy coordinates intact.
// Related: internal/tui/view/chat.go, internal/tui/view/usage.go.
package view

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	"github.com/keonho-kim/meca/internal/tui/locale"
)

func welcome(screen tcell.Screen, lang locale.Language, width, rows int) {
	if rows < 7 || width < 26 {
		return
	}
	c := panel(screen, lang, width, rows+1)
	if c.width > 76 {
		c.width = 76
		c.left = (width - c.width) / 2
	}
	// Offer a short path to configuration and navigation without filling the transcript.
	cols := 1
	if c.width >= 50 {
		cols = 2
	}
	entries := [...]struct{ command, label string }{
		{"!model", "Model settings"}, {"!dir", "Browse files"},
		{"!mode", "Mode"}, {"!skills", "Skills"},
		{"!config", "Session and runtime information"}, {"!usage", "Tokens & cost"},
	}
	n := min(len(entries)/cols, rows-3)
	top := 1 + (rows-n-2)/2
	c.heading(top, "◆ MECA  /  The Coding Agent", 0)
	for i, item := range entries[:n*cols] {
		x := i % cols * c.width / cols
		y := top + 2 + i/cols
		c.put(x, y, 9, item.command, panelColor(1+i%cols).Bold(true))
		c.put(x+9, y, c.width/cols-10, lang.Text(item.label), tcell.StyleDefault)
	}
}

func composerHeading(screen tcell.Screen, d ChatDisplay, width int) {
	y := d.Layout.CandidateY - 1
	if y <= d.Layout.SwarmRows || width < 16 {
		return
	}
	c := panelCanvas{screen: screen, width: width, height: y + 1, lang: d.Activity.Language}
	accent := panelColor(0)
	if d.Swarm != nil && d.Swarm.BoardFocused() {
		accent = panelColor(1)
	}
	label := "◆ " + d.Mode
	if width >= 32 && !d.Activity.Swarm {
		label = "◆ MECA  /  " + d.Mode
	}
	if d.Activity.Swarm {
		label = "◆ " + c.lang.Text("Input")
	}
	if d.Candidates.Open {
		label = "◆ " + d.Candidates.title()
		if len(d.Candidates.Items) > 0 {
			label += fmt.Sprintf("  %d/%d", d.Candidates.Selected+1, len(d.Candidates.Items))
		}
	}
	size := Text(screen, 0, y, width, label, accent.Bold(true))
	right := width
	if d.Project != "" {
		project := c.lang.Text("Project") + "  " + d.Project
		if n := uniseg.StringWidth(project); size+8+n <= width {
			c.right(right, y, project, tcell.StyleDefault.Dim(true))
			right -= n + 2
		}
	}
	if u := d.Usage; u.Input > 0 && u.Breakdown.MeasuredInput == u.Input && !d.Candidates.Open {
		ratio := float64(u.CacheRead) / float64(u.Input)
		hit := fmt.Sprintf("%s %.1f%%", c.lang.Text("Cache hit"), ratio*100)
		if free := right - size - uniseg.StringWidth(hit); free >= 17 {
			c.right(right, y, hit, panelColor(1))
			right -= uniseg.StringWidth(hit) + 2
			n := min(free-8, 14)
			c.meter(right-n, y, n, ratio, 1)
			right -= n + 1
		}
	}
	if n := right - size - 1; n > 0 {
		screen.FillArea(size+1, y, n, 1, '─', accent.Dim(true))
	}
}
