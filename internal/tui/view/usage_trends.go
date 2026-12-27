// Purpose: Align daily token volume with absolute provider costs on one UTC time axis.
// Pattern: Bounded terminal plots over an immutable two-week report.
// Usage: The usage panel gives spare rows to charts after reserving model navigation.
// Related: internal/tui/view/usage.go, internal/agent/model/report.go.
package view

import (
	"math"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	"github.com/keonho-kim/meca/internal/agent/model"
)

func providerInk(i int, p model.ProviderTrend) tcell.Style {
	if p.Other {
		return tcell.StyleDefault.Foreground(tcell.NewHexColor(0x818b99))
	}
	if p.Provider == "" {
		return tcell.StyleDefault.Foreground(tcell.NewHexColor(0xa9b9ca))
	}
	return panelColor([...]int{0, 2, 3, 4}[i%4])
}

func modelInk(series []model.ProviderTrend, provider string) tcell.Style {
	for i, p := range series {
		if p.Provider == provider || p.Other {
			return providerInk(i, p)
		}
	}
	return tcell.StyleDefault.Dim(true)
}

func (c panelCanvas) providerName(p model.ProviderTrend) string {
	if p.Other {
		return c.lang.Text("Other providers")
	}
	if p.Provider == "" {
		return c.lang.Text("Unattributed")
	}
	return p.Provider
}

// Prefer one line with amounts, then names alone, then two lines. Exact
// amounts remain available in the scrollable detail pane on every layout.
func (c panelCanvas) legend(series []model.ProviderTrend, y, limit int) int {
	x, row := 0, 0
	labels := make([]string, len(series))
	for _, full := range []bool{true, false} {
		x, row = 0, 0
		for i, p := range series {
			label := "■ " + c.providerName(p)
			if full {
				label += " " + c.lang.Amount(&p.Total, p.Estimated)
			}
			size := uniseg.StringWidth(label)
			if x+size > c.width {
				x = 0
				row++
			}
			x += size + 2
			labels[i] = label
		}
		if row == 0 {
			break
		}
	}
	if len(series) == 0 || row >= limit {
		return 0
	}
	x, row = 0, 0
	for i, p := range series {
		size := uniseg.StringWidth(labels[i])
		if x != 0 && x+size > c.width {
			x = 0
			row++
		}
		c.put(x, y+row, size, labels[i], providerInk(i, p))
		x += size + 2
	}
	return row + 1
}

func (c panelCanvas) trends(report *model.UsageReport, top, space int) int {
	var peakCost, sum float64
	var peakTokens, tokens int64
	var priced, partial, estimated bool
	for _, d := range report.Days {
		tokens += max(0, d.Tokens)
		peakTokens = max(peakTokens, d.Tokens)
		sum += d.Cost
		peakCost = max(peakCost, d.Cost)
		priced = priced || d.Priced
		partial = partial || d.Partial
	}
	for _, p := range report.Providers {
		estimated = estimated || p.Estimated
	}
	if tokens == 0 && !priced && !partial {
		return 0
	}
	cost := "—"
	if priced {
		cost = c.lang.Amount(&sum, estimated)
		if partial || report.Unavailable > 0 {
			cost += "+"
		}
	}
	// Reserve model rows and the shared dates before allocating the plots.
	height := min(19, space-min(4, max(2, space/4)))
	y := top
	if height >= 11 {
		y++
	}
	// Lay the legend out after the plots. A short chart keeps its model table.
	legendRows := 0
	if len(report.Providers) > 0 && height >= 7 {
		legendRows = min(2, height-6)
	}
	plots := height - (y - top) - 3 - legendRows
	line := max(1, plots*2/5)
	bars := plots - line
	title := func(label, value, peak string, color int) {
		prefix := label + "  ·  14D"
		c.put(0, y, c.width-uniseg.StringWidth(value)-1, prefix, panelColor(color).Bold(true))
		if peak != "" {
			suffix := c.lang.Text("Peak") + " " + peak
			if uniseg.StringWidth(prefix+value+suffix)+5 <= c.width {
				c.put(uniseg.StringWidth(prefix)+3, y, c.width, suffix, tcell.StyleDefault.Dim(true))
			}
		}
		c.right(c.width, y, value, tcell.StyleDefault.Bold(true))
		y++
	}
	title(c.lang.Text("Tokens"), usageCount(tokens), usageCount(peakTokens), 1)
	c.tokenLine(report, y, line, peakTokens)
	y += line
	peak := ""
	if priced {
		peak = c.lang.Amount(&peakCost, estimated)
	}
	title("USD", cost, peak, 0)
	c.costBars(report, y, bars, peakCost)
	y += bars
	muted := tcell.StyleDefault.Dim(true)
	c.put(0, y, 5, report.Through.AddDate(0, 0, 1-model.UsageDays).Format("01/02"), muted)
	legend := 0
	if legendRows > 0 {
		legend = c.legend(report.Providers, y+1, legendRows)
	}
	if len(report.Providers) > 0 && legend == 0 {
		hint := "Space " + c.lang.Text("Usage details")
		if uniseg.StringWidth(hint)+16 > c.width {
			hint = "Space"
		}
		c.put((c.width-uniseg.StringWidth(hint)-4)/2, y, c.width, hint, panelColor(1).Bold(true))
	} else if c.width >= 48 {
		c.put(dayColumn(model.UsageDays/2, c.width)-2, y, 5, report.Through.AddDate(0, 0, 1-model.UsageDays/2).Format("01/02"), muted)
	}
	c.right(c.width, y, report.Through.Format("01/02")+" UTC", muted)
	return y + 1 + legend - top
}

func dayColumn(i, width int) int { return (2*i + 1) * width / (2 * model.UsageDays) }

// Two horizontal dots and four vertical dots per Braille cell. Connecting
// consecutive samples also covers abrupt spikes on narrow terminals.
func (c panelCanvas) tokenLine(r *model.UsageReport, y, h int, peak int64) {
	if peak == 0 {
		c.put(0, y+h-1, c.width, strings.Repeat("─", c.width), tcell.StyleDefault.Dim(true))
		return
	}
	dots := make([]byte, c.width*h)
	mask := [2][4]byte{{1, 2, 4, 64}, {8, 16, 32, 128}}
	prevX, prevY := 0, 0
	for i, d := range r.Days {
		x := dayColumn(i, c.width) * 2
		v := int(math.Round(float64(peak-max(0, d.Tokens)) / float64(peak) * float64(h*4-1)))
		if i == 0 {
			prevX, prevY = x-1, v
		}
		last := prevY
		for col := prevX + 1; col <= x; col++ {
			next := prevY + int(math.Round(float64((v-prevY)*(col-prevX))/float64(x-prevX)))
			for px := min(last, next); px <= max(last, next); px++ {
				dots[px/4*c.width+col/2] |= mask[col%2][px%4]
			}
			last = next
		}
		prevX, prevY = x, v
	}
	for i, b := range dots {
		if b != 0 {
			c.put(i%c.width, y+i/c.width, 1, string(rune(0x2800)+rune(b)), panelColor(1).Bold(true))
		}
	}
}

// The two half cells can have different colors. Quantizing the cumulative
// boundaries preserves total height independently of the provider count.
func (c panelCanvas) costBars(r *model.UsageReport, y, h int, peak float64) {
	width := max(1, c.width/model.UsageDays-1)
	for i, d := range r.Days {
		x := dayColumn(i, c.width)
		if d.Cost <= 0 {
			mark := "·"
			switch {
			case d.Priced && d.Partial:
				mark = "0+"
			case d.Priced:
				mark = "0"
			case d.Partial:
				mark = "—"
			}
			n := uniseg.StringWidth(mark)
			c.put(x-n/2, y+h-1, n, mark, tcell.StyleDefault.Dim(true))
			continue
		}
		levels := max(1, int(math.Round(d.Cost/peak*float64(2*h))))
		var prev tcell.Style
		z, amount := 0, 0.
		for j, p := range r.Providers {
			amount += p.USD[i]
			bound := min(levels, int(math.Round(amount/d.Cost*float64(levels))))
			ink := providerInk(j, p)
			for ; z < bound; z++ {
				if z%2 == 0 {
					prev = ink
					if z+1 < levels {
						continue
					}
				}
				glyph, style := "▄", prev
				if z%2 != 0 {
					if ink == prev {
						glyph = "█"
					} else {
						style = prev.Background(ink.GetForeground())
					}
				}
				c.put(x-width/2, y+h-1-z/2, width, strings.Repeat(glyph, width), style)
			}
		}
	}
}
