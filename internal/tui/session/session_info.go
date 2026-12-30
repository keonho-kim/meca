// Purpose: Project the selected conversation and current measurements into the settings panel.
// Pattern: Event-loop snapshot.
// Usage: renderConfig rebuilds these rows while the dashboard is open.
// Related: internal/tui/view/panels.go, internal/tui/session/config_view.go.
package session

import (
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func (a *app) sessionRows(info *configDetails) []view.Metric {
	t := a.language.Text
	tokens := a.chat.displayTokens()
	stats := a.chat.measurements
	rate := func(n *float64) string {
		if n == nil {
			return "—"
		}
		return a.language.Format("%.1f", *n)
	}
	speed := "TPS"
	v := stats.TPS
	if v == nil && stats.AverageTPS != nil {
		speed += " · " + t("Average")
		v = stats.AverageTPS
	}
	ttft := "—"
	if stats.FirstOutputMillis != nil {
		ttft = a.language.Format("%d ms", *stats.FirstOutputMillis)
	}
	used, limit := processmemory.Reservations()
	sel := a.connection.selection
	model := sel.Model
	if model == "" {
		model = "—"
	} else {
		for _, provider := range connection.Providers() {
			if sel.Connection.Kind == provider.Kind {
				model += "  ·  " + provider.Label
				break
			}
		}
	}
	memory := a.memory.label
	if memory == "" {
		memory = "—"
	}
	context, ratio := "—", 0.0
	if c := stats.LastContext; c != nil {
		context = a.language.Format("%d", c.Input)
		if c.Source == "estimate" {
			context = "≈" + context
		}
		if c.Window > 0 {
			context += " / " + a.language.Format("%d", c.Window)
			ratio = float64(c.Input) / float64(c.Window)
		}
		if c.CompactThreshold > 0 {
			context += "  ·  " + t("Compress Memory") + " " + a.language.Format("%d", c.CompactThreshold)
		}
	}
	return []view.Metric{
		{Label: "ID", Value: a.opts.Session.ID},
		{Label: t("model"), Value: model},
		{Label: t("Mode"), Value: a.team.mode.String()},
		{Label: t("Extensions")},
		{Label: info.browser.Label, Value: view.ExtensionLabel(a.language, info.browser.State)},
		{Label: "MCP", Value: info.servers},
		{Label: t("Performance")},
		{Label: "CTX", Value: context, Ratio: ratio},
		{Label: speed, Value: rate(v) + "  ·  TTFT " + ttft},
		{Label: t("Throughput"), Value: rate(stats.ThroughputTPS) + " tok/s"},
		{Label: t("Session TPS"), Value: rate(tokens.SessionTPS())},
		{Label: t("Model queue"), Value: a.language.Format("%d ms  ·  %s %d ms", stats.ModelWaitMillis, t("Request prep"), stats.PreparationMillis)},
		{Label: t("Active calls"), Value: a.language.Format("%d  ·  %s %d", stats.ActiveCalls, t("Pending usage"), stats.PendingUsage)},
		{Label: t("Runtime")},
		{Label: t("Memory"), Value: memory},
		{Label: t("Reserved"), Value: a.language.Format("%d / %d MiB", used>>20, limit>>20), Ratio: float64(used) / float64(max(1, limit))},
		{Label: "SQLite", Value: info.storage},
	}
}
