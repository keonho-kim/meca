// Purpose: Render responsive spending, token trends and model shares in the terminal.
// Pattern: Stateless terminal dashboard over a bounded usage report.
// Usage: Usage returns the clamped model offset and visible page size.
// Related: internal/tui/session/usage_panel.go, internal/agent/model/report.go.
package view

import (
	"fmt"
	"math"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

func Usage(screen tcell.Screen, lang locale.Language, report *model.UsageReport, all, failed, details bool, offset, width, height int) (int, int) {
	c := panel(screen, lang, width, height)
	normal := tcell.StyleDefault
	muted := normal.Dim(true)
	title := "◆ MECA  /  " + lang.Text("Tokens & cost")
	current, global := " "+lang.Text("Current session")+" ", " "+lang.Text("All sessions")+" "
	if report != nil && all {
		count := fmt.Sprintf("· %d ", report.Sessions)
		if uniseg.StringWidth(global+count)+len("!usage ") <= c.width {
			global += count
		}
	}
	active := panelColor(0).Reverse(true).Bold(true)
	position := c.width - uniseg.StringWidth(global) - 1
	if position > uniseg.StringWidth(title+current)+1 {
		left, right := active, muted
		if all {
			left, right = right, left
		}
		c.right(position, 0, current, left)
		c.right(c.width, 0, global, right)
	} else {
		if !all {
			global = current
		}
		position = c.width - uniseg.StringWidth(global)
		if position < uniseg.StringWidth(title)+1 {
			title = lang.Text("Tokens & cost")
		}
		if position < uniseg.StringWidth(title)+1 {
			title = "!usage"
		}
		if position <= len("!usage") {
			title = ""
		}
		c.put(max(0, position), 0, c.width, global, active)
	}
	c.put(0, 0, max(1, position-1), title, normal.Bold(true))
	if failed || report == nil {
		status := "Loading…"
		if failed {
			status = "Usage unavailable"
		}
		c.put(0, 2, c.width, lang.Text(status), muted)
		return 0, 1
	}
	total := report.Total
	price := lang.Amount(total.Cost, total.Estimated())
	if total.CostPartial && total.Cost != nil {
		price += "+"
	}
	hit := "—"
	measuredCache := total.Input > 0 && total.Breakdown.MeasuredInput == total.Input
	if measuredCache {
		hit = fmt.Sprintf("%.1f%%", 100*float64(total.CacheRead)/float64(total.Input))
	}
	values := [...]string{price, usageCount(total.Input), usageCount(total.Output), hit}
	labels := [...]string{"TOTAL COST", "INPUT", "OUTPUT", "Cache hit"}
	y := 1
	if c.width >= 44 && height >= 11 && uniseg.StringWidth(price) <= c.width/4-2 {
		for i := range values {
			x, limit := i*c.width/4, (i+1)*c.width/4
			if i < 3 {
				limit -= 2
			}
			c.card(x, limit-x, i, labels[i], values[i])
		}
		y = 5
	} else {
		// Compact terminals keep the charge and both token directions.
		c.put(0, y, c.width, price, panelColor(0))
		summary := "↑" + values[1] + "  ↓" + values[2]
		if uniseg.StringWidth(summary) > c.width {
			summary = "↑" + shortTokens(total.Input) + " ↓" + shortTokens(total.Output)
		}
		if uniseg.StringWidth(price+summary)+1 > c.width {
			y++
		}
		c.right(c.width, y, summary, panelColor(1))
		y++
	}
	if report.Unavailable > 0 {
		c.put(0, y, c.width, fmt.Sprintf("! %s · %d", lang.Text("Usage unavailable"), report.Unavailable), panelColor(3))
		y++
	}
	if c.height-y < 2 {
		// Keep the totals visible, but don't claim there's a scrollable row.
		c.screen.FillArea(c.left, 0, c.width, 1, ' ', tcell.StyleDefault)
		c.put(0, 0, c.width, lang.Text("Resize terminal"), panelColor(3))
		return 0, 0
	}
	if details {
		return c.usageDetails(report, y, offset, hit)
	}
	if c.width >= 28 && height-y >= 8 {
		y += c.trends(report, y, height-y)
	}
	if height-y > 4 {
		y++
	}
	return c.models(report, y, offset)
}

// Two arrow-prefixed counts fit side by side at the minimum 12 columns.
func shortTokens(n int64) string {
	for _, unit := range []string{"", "k", "M", "B", "T", "P", "E"} {
		if n < 1000 {
			return fmt.Sprint(n) + unit
		}
		n /= 1000
	}
	return "—"
}

func usageCount(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.2fB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.2fM", float64(n)/1e6)
	case n >= 10000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	default:
		return fmt.Sprint(n)
	}
}

func (c panelCanvas) models(report *model.UsageReport, y, offset int) (int, int) {
	total := report.Total
	rows := total.Costs
	page := c.height - y - 1
	offset = min(max(0, offset), max(0, len(rows)-page))
	muted := tcell.StyleDefault.Dim(true)
	c.put(0, y, c.width-11, c.lang.Text("Cost by model"), tcell.StyleDefault.Bold(true))
	if len(rows) == 0 {
		c.put(0, y+1, c.width, c.lang.Text("No priced calls"), muted)
		return 0, page
	}
	if len(rows) > page {
		c.right(c.width, y, fmt.Sprintf("%d–%d / %d", offset+1, offset+page, len(rows)), muted)
	}
	for i := offset; i < min(offset+page, len(rows)); i++ {
		row := rows[i]
		line := y + 1 + i - offset
		accent := modelInk(report.Providers, row.Provider)
		amount := c.lang.Amount(&row.USD, row.Estimated)
		name := row.Provider + " · " + row.Model
		if uniseg.StringWidth(amount) > c.width {
			c.put(0, line, c.width, c.lang.Text("Resize terminal"), panelColor(3))
			continue
		}
		c.put(0, line, 1, "●", accent)
		c.right(c.width, line, amount, tcell.StyleDefault.Bold(true))
		stop := c.width - uniseg.StringWidth(amount) - 1
		if c.width >= 60 && stop >= 41 && total.Cost != nil && *total.Cost > 0 {
			ratio := min(1.0, row.USD / *total.Cost)
			stop = min(c.width-12, stop)
			left := min(stop-13, c.width*3/5, 54)
			bar := stop - left - 8
			filled := int(math.Round(float64(bar) * ratio))
			c.put(left, line, bar, strings.Repeat("─", bar), muted)
			c.put(left, line, bar, strings.Repeat("▅", filled), accent.Bold(true))
			c.right(stop-1, line, fmt.Sprintf("%.1f%%", 100*ratio), accent)
			stop = left
		}
		if uniseg.StringWidth(name) > stop-3 {
			name = row.Model
		}
		c.put(2, line, stop-3, modelLabel(name, stop-3), tcell.StyleDefault)
	}
	return offset, page
}
