// Purpose: Project the selected conversation and current measurements into the settings panel.
// Pattern: Event-loop snapshot.
// Usage: renderConfig rebuilds these rows while the dashboard is open.
// Related: internal/tui/view/panels.go, internal/tui/session/config_view.go.
package session

import (
	"fmt"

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
		return fmt.Sprintf("%.1f", *n)
	}
	speed := "TPS"
	v := stats.TPS
	if v == nil && stats.AverageTPS != nil {
		speed += " · " + t("Average")
		v = stats.AverageTPS
	}
	ttft := "—"
	if stats.FirstOutputMillis != nil {
		ttft = fmt.Sprintf("%d ms", *stats.FirstOutputMillis)
	}
	cached := "—"
	var hit float64
	if tokens.Input > 0 && tokens.Breakdown.MeasuredInput == tokens.Input {
		hit = float64(tokens.CacheRead) / float64(tokens.Input)
		cached = a.language.Format("%.1f%%  ↓ %d  ↑ %d", 100*hit, tokens.CacheRead, tokens.CacheWrite)
	}
	used, limit := processmemory.Reservations()
	browser := "—"
	if info.browser {
		browser = "✓ " + t("Swarm ready")
	}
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
	return []view.Metric{
		{Label: "ID", Value: a.opts.Session.ID},
		{Label: t("model"), Value: model},
		{Label: t("Mode"), Value: a.team.mode.String()},
		{Label: t("Tokens & cost")},
		{Label: t("Tokens"), Value: a.language.Format("%s %d · %s %d", t("INPUT"), tokens.Input, t("OUTPUT"), tokens.Output)},
		{Label: t("Cache hit"), Value: cached, Ratio: hit},
		{Label: "USD", Value: a.language.Charge(tokens)},
		{Label: t("Performance")},
		{Label: speed, Value: rate(v) + "  ·  TTFT " + ttft},
		{Label: t("Throughput"), Value: rate(stats.ThroughputTPS) + " tok/s"},
		{Label: t("Session TPS"), Value: rate(tokens.SessionTPS())},
		{Label: t("Model queue"), Value: fmt.Sprintf("%d ms  ·  %s %d ms", stats.ModelWaitMillis, t("Request prep"), stats.PreparationMillis)},
		{Label: t("Active calls"), Value: fmt.Sprintf("%d  ·  %s %d", stats.ActiveCalls, t("Pending usage"), stats.PendingUsage)},
		{Label: t("Runtime")},
		{Label: t("Memory"), Value: memory},
		{Label: t("Reserved"), Value: fmt.Sprintf("%d / %d MiB", used>>20, limit>>20), Ratio: float64(used) / float64(max(1, limit))},
		{Label: "SQLite", Value: info.storage},
		{Label: "Browser", Value: browser},
		{Label: "MCP", Value: info.servers},
	}
}
