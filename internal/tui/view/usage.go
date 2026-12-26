// Purpose: Render responsive spending, token trends and model shares in the terminal.
// Pattern: Stateless terminal dashboard over a bounded usage report.
// Usage: Usage returns the clamped model offset and visible page size.
// Related: internal/tui/session/usage_panel.go, internal/agent/model/report.go.
package view

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

var usagePalette = [...]int32{0x22b8a5, 0x6297ed, 0xb087ed, 0xe4a443, 0xe07595}

type usageCanvas struct {
	screen              tcell.Screen
	lang                locale.Language
	left, width, height int
}

func usageColor(i int) tcell.Style {
	return tcell.StyleDefault.Foreground(tcell.NewHexColor(usagePalette[i%len(usagePalette)]))
}

func (c usageCanvas) put(x, y, w int, s string, style tcell.Style) {
	if y >= 0 && y < c.height && x >= 0 && x < c.width && w > 0 {
		Text(c.screen, c.left+x, y, min(w, c.width-x), s, style)
	}
}

func (c usageCanvas) right(end, y int, s string, style tcell.Style) {
	w := uniseg.StringWidth(s)
	c.put(end-w, y, w, s, style)
}

func Usage(screen tcell.Screen, lang locale.Language, report *model.UsageReport, all, failed bool, offset, width, height int) (int, int) {
	pad := min(3, width/36)
	c := usageCanvas{screen, lang, pad, width - 2*pad, height}
	normal := tcell.StyleDefault
	muted := normal.Dim(true)
	title := "◆ MECA  /  " + lang.Text("Tokens & cost")
	current, global := " "+lang.Text("Current session")+" ", " "+lang.Text("All sessions")+" "
	if report != nil && all {
		global += fmt.Sprintf("· %d ", report.Sessions)
	}
	active := usageColor(0).Reverse(true).Bold(true)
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
			title = "◆"
		}
		c.right(c.width, 0, global, active)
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
	if c.width < 34 || height < 8 {
		c.put(0, 2, c.width, lang.Charge(report.Total), usageColor(0))
		c.put(0, 3, c.width, lang.Text("Resize terminal"), muted)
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
	cards := 4
	if c.width < 58 {
		cards = 3
	}
	for i := 0; i < cards; i++ {
		x, limit := i*c.width/cards, (i+1)*c.width/cards
		w := limit - x
		if i+1 < cards {
			w -= 2
		}
		style := usageColor(i)
		c.put(x, 2, w, lang.Text(labels[i]), muted)
		c.put(x, 3, w, values[i], style.Bold(true))
		c.put(x, 4, w, strings.Repeat("━", w), style.Dim(true))
	}
	y := 5
	if height >= 14 && c.width >= 50 {
		d := total.Breakdown
		line := func(text string) { c.put(0, y, c.width, text, muted); y++ }
		if measuredCache {
			if cards < 4 {
				line(lang.Text("Cache hit") + " " + hit)
			}
			line(fmt.Sprintf("%s %s  ·  %s ↓ %s  ↑ %s", lang.Text("Plain input"), usageCount(total.Input-total.CacheRead-total.CacheWrite), lang.Text("Usage cache"), usageCount(total.CacheRead), usageCount(total.CacheWrite)))
		} else {
			line(lang.Text("Usage cache") + " —")
		}
		if d.SingleTokens+d.TeamTokens+d.SwarmTokens > 0 {
			line(fmt.Sprintf("Single %s  ·  Team %s  ·  Swarm %s", usageCount(d.SingleTokens), usageCount(d.TeamTokens), usageCount(d.SwarmTokens)))
		}
		if d.MeasuredOutput > 0 {
			line(fmt.Sprintf("%s %s  ·  %s %s", lang.Text("Reasoning tokens"), usageCount(d.Reasoning), lang.Text("Other output"), usageCount(d.MeasuredOutput-d.Reasoning)))
		}
		if d.InputUSD+d.CacheUSD+d.OutputUSD > 0 {
			line(fmt.Sprintf("≈ %s $%.4f  ·  %s $%.4f  ·  %s $%.4f", lang.Text("INPUT"), d.InputUSD, lang.Text("Usage cache"), d.CacheUSD, lang.Text("OUTPUT"), d.OutputUSD))
		}
		show := func(key string, n int64, usd float64) {
			if n == 0 || y >= height-3 {
				return
			}
			text := fmt.Sprintf("%s ×%d", lang.Text(key), n)
			if usd > 0 {
				text += "  ·  " + lang.Amount(&usd, total.Estimated())
			}
			line(text)
		}
		show("Inference calls", d.InferenceCalls, d.InferenceUSD)
		show("Swarm compacting", d.CompactCalls, d.CompactUSD)
		show("Including child calls", d.ChildCalls, d.ChildUSD)
		show("Including retry calls", d.RetryCalls, d.RetryUSD)
	}
	if report.Unavailable > 0 {
		c.put(0, y, c.width, fmt.Sprintf("! %s · %d", lang.Text("Usage unavailable"), report.Unavailable), usageColor(3))
		y++
	}
	if height-y >= 10 {
		y++
		rows := min(8, max(2, (height-y-5)/2))
		w := c.width
		if w >= 72 {
			w = (w - 4) / 2
		}
		c.trend(report, 0, y, w, rows, true)
		if w != c.width {
			c.trend(report, c.width-w, y, w, rows, false)
		}
		y += rows + 3
	}
	if height-y > 4 && y == 5 {
		y++
	}
	return c.models(total, y, offset)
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

func (c usageCanvas) trend(report *model.UsageReport, x, y, w, h int, cost bool) {
	var values [14]float64
	peak, sum := 0.0, 0.0
	for i, d := range report.Days {
		value := float64(d.Tokens)
		if cost {
			value = d.Cost
		}
		values[i] = value
		peak = max(peak, value)
		sum += value
	}
	accent := usageColor(1)
	title, amount := c.lang.Text("Tokens"), usageCount(int64(sum))
	if cost {
		accent = usageColor(0)
		title, amount = "USD", c.lang.Amount(&sum, report.Total.Estimated())
		if report.Total.Cost == nil {
			amount = "—"
		}
	}
	muted := tcell.StyleDefault.Dim(true)
	c.put(x, y, w-12, title+"  ·  14D", accent.Bold(true))
	c.right(x+w, y, amount, tcell.StyleDefault.Bold(true))
	barWidth := max(1, w/len(values)-1)
	for i, v := range values {
		l := x + i*(w-barWidth)/(len(values)-1)
		blocks := 0
		if peak > 0 && v > 0 {
			blocks = max(1, int(math.Round(v/peak*float64(8*h))))
		}
		for j := 0; j < h; j++ {
			fill := min(8, max(0, blocks-8*j))
			if fill == 0 {
				c.put(l, y+h-j, 1, "·", muted)
				continue
			}
			glyph := string('▁' + rune(fill-1))
			c.put(l, y+h-j, barWidth, strings.Repeat(glyph, barWidth), accent.Bold(i == len(values)-1))
		}
	}
	start := report.Through.Add(-time.Duration(len(values)-1) * 24 * time.Hour)
	c.put(x, y+h+1, 8, start.Format("01/02"), muted)
	c.right(x+w, y+h+1, report.Through.Format("01/02")+" UTC", muted)
}

func (c usageCanvas) models(total model.TokenUsage, y, offset int) (int, int) {
	rows := total.Costs
	page := max(1, c.height-y-1)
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
		accent := usageColor(i)
		amount := c.lang.Amount(&row.USD, row.Estimated)
		name := row.Provider + " · " + row.Model
		c.put(0, line, 1, "●", accent)
		c.right(c.width, line, amount, tcell.StyleDefault.Bold(true))
		stop := c.width - max(12, uniseg.StringWidth(amount)+1)
		if c.width >= 60 && stop >= 41 && total.Cost != nil && *total.Cost > 0 {
			ratio := min(1.0, row.USD / *total.Cost)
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
		c.put(2, line, stop-3, name, tcell.StyleDefault)
	}
	return offset, page
}
