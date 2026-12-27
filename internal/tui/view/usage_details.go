// Purpose: Preserve cost and token evidence outside the compact trend panel.
// Pattern: Small scrollable projection of an existing snapshot.
// Usage: Space switches views without another storage read.
// Related: internal/tui/view/usage.go, internal/tui/session/usage_panel.go.
package view

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/tui/textlayout"
)

func (c panelCanvas) usageDetails(report *model.UsageReport, y, offset int, hit, today string) (int, int) {
	t := report.Total
	d := t.Breakdown
	l := c.lang
	rows := make([]Metric, 0, 22)
	add := func(label, value string) {
		if value != "" && uniseg.StringWidth(label+value)+2 > c.width {
			rows = append(rows, Metric{Label: label})
			for line := range textlayout.Rows(value, c.width) {
				rows = append(rows, Metric{Value: line.Text})
			}
			return
		}
		rows = append(rows, Metric{Label: label, Value: value})
	}
	estimated := t.Estimated()
	amount := func(n float64) string { return l.Amount(&n, estimated) }
	if today != "" {
		add(l.Text("Today (UTC)"), today)
	}
	add(l.Text("INPUT"), l.Format("%d", t.Input))
	add(l.Text("OUTPUT"), l.Format("%d", t.Output))
	add(l.Text("Cache hit"), hit)
	if d.MeasuredInput > 0 && d.MeasuredInput == t.Input {
		add(l.Text("Plain input"), l.Format("%d", t.Input-t.CacheRead-t.CacheWrite))
		add(l.Text("Usage cache"), l.Format("↓ %d  ↑ %d", t.CacheRead, t.CacheWrite))
	}
	if d.MeasuredOutput > 0 {
		add(l.Text("Reasoning tokens"), l.Format("%d", d.Reasoning))
		add(l.Text("Other output"), l.Format("%d", d.MeasuredOutput-d.Reasoning))
	}
	if d.SingleTokens+d.TeamTokens+d.SwarmTokens > 0 {
		add(l.Text("Mode"), "")
		add("Single", l.Format("%d", d.SingleTokens))
		add("Team", l.Format("%d", d.TeamTokens))
		add("Swarm", l.Format("%d", d.SwarmTokens))
	}
	if d.InputUSD+d.CacheUSD+d.OutputUSD > 0 {
		add("USD", "")
		add(l.Text("INPUT"), l.Amount(&d.InputUSD, true))
		add(l.Text("Usage cache"), l.Amount(&d.CacheUSD, true))
		add(l.Text("OUTPUT"), l.Amount(&d.OutputUSD, true))
	}
	if d.InferenceCalls+d.CompactCalls+d.ChildCalls+d.RetryCalls > 0 {
		add(l.Text("Usage calls"), "")
	}
	calls := func(label string, n int64, cost float64) {
		if n == 0 {
			return
		}
		value := fmt.Sprintf("×%d", n)
		if cost > 0 {
			value += "  ·  " + amount(cost)
		}
		add(l.Text(label), value)
	}
	calls("Inference calls", d.InferenceCalls, d.InferenceUSD)
	calls("Swarm compacting", d.CompactCalls, d.CompactUSD)
	calls("Including child calls", d.ChildCalls, d.ChildUSD)
	calls("Including retry calls", d.RetryCalls, d.RetryUSD)
	if len(report.Providers) > 0 {
		add("USD · 14D", "")
		for _, p := range report.Providers {
			add(c.providerName(p), l.Amount(&p.Total, p.Estimated))
		}
	}
	page := c.height - y - 1
	offset = min(max(offset, 0), max(0, len(rows)-page))
	c.put(0, y, c.width-10, l.Text("Usage details"), tcell.StyleDefault.Bold(true))
	if len(rows) > page {
		c.right(c.width, y, fmt.Sprintf("%d–%d / %d", offset+1, offset+page, len(rows)), panelColor(1))
	}
	for i, row := range rows[offset:min(len(rows), offset+page)] {
		line := y + 1 + i
		if row.Value == "" {
			c.heading(line, "◆ "+row.Label, 2)
			continue
		}
		col := c.width - uniseg.StringWidth(row.Value) - 1
		c.put(0, line, col, row.Label, tcell.StyleDefault.Dim(true))
		c.right(c.width, line, row.Value, panelColor(0).Bold(true))
	}
	return offset, page
}
