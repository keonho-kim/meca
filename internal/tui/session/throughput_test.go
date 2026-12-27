// Purpose: Verify current call timing and token totals follow their independent lifetimes.
// Pattern: Terminal event projection tests.
// Usage: go test ./internal/tui/session -run TestThroughput.
// Related: internal/tui/session/runtime_events.go, internal/tui/view/tokens.go.
package session

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/agent/work"
)

func TestThroughputAcrossNestedAssignments(t *testing.T) {
	a := screenFixture(t)
	a.team.mode = work.Swarm
	a.work.state = workerAgent
	a.chat.tokenTotal = model.TokenUsage{Input: 123456, Output: 12345}
	a.chat.meter = usage.New(time.Now())
	team := a.chat.meter.Child()
	for _, n := range []int64{20, 40} {
		call := team.Child().Begin()
		call.Observe(&model.TokenUsage{Input: 100, Output: n, Cost: new(0.001)}, record.ModelActivity{Speed: record.OutputSpeed{Throughput: record.Throughput{Output: n, Duration: 2 * time.Second}}})
	}
	a.screen.SetSize(80, 24)
	a.render()
	if got := screenLine(a.screen, 0, 80); !strings.Contains(got, "TPS 15.0") || !strings.Contains(got, "$0.002") {
		t.Fatal(got)
	}
	a.showConfig()
	a.render()
	if text := strings.Join(screenRows(a, 24), " "); !strings.Contains(text, "30.0") || strings.Contains(text, "$0.002") {
		t.Fatal(text)
	}
	a.configPanel = &configPanel{usage: &usagePanel{details: true, report: &model.UsageReport{Total: a.chat.displayTokens()}}}
	a.render()
	text := strings.Join(screenRows(a, 24), " ")
	for _, part := range []string{a.language.Format("%d", 123656), a.language.Format("%d", 12405), "$0.002"} {
		if !strings.Contains(text, part) {
			t.Fatal(part, text)
		}
	}
}

func TestUsageDashboardScopes(t *testing.T) {
	a := screenFixture(t)
	a.opts.UsageReport = func(ctx context.Context, project, id string) (model.UsageReport, error) {
		name := "all-model"
		if id != "" {
			name = "single-model"
		}
		report := model.UsageReport{
			Through:   time.Date(2026, time.December, 27, 0, 0, 0, 0, time.UTC),
			Total:     model.TokenUsage{Cost: new(1.5), Costs: []model.ModelCost{{Provider: "openai", Model: name, USD: 1.5, Estimated: true}}},
			Providers: []model.ProviderTrend{{Provider: "openai", Total: 1.5, Estimated: true}},
		}
		report.Days[12] = model.UsageDay{Tokens: 100, Cost: 1.25, Priced: true}
		report.Days[13] = model.UsageDay{Tokens: 25, Cost: 0.25, Priced: true, Estimated: true}
		report.Providers[0].USD[12] = 1.25
		report.Providers[0].USD[13] = 0.25
		return report, nil
	}
	press := func(k tcell.Key) { a.keyEvent(tcell.NewEventKey(k, "", 0)) }
	typeInput(a, "!usage")
	press(tcell.KeyEnter)
	for _, want := range []string{"all-model", "single-model"} {
		if a.configPanel == nil || a.configPanel.usage == nil {
			t.Fatal("usage dashboard missing")
		}
		select {
		case n := <-a.events:
			a.receive(n)
		case <-time.After(5 * time.Second):
			t.Fatal("usage report did not arrive")
		}
		a.render()
		totals := strings.Join(screenRows(a, 5), " ")
		if !strings.Contains(totals, a.language.Amount(new(1.5), true)) || !strings.Contains(totals, a.language.Amount(new(0.25), true)) {
			t.Fatal("missing cumulative or daily charge", totals)
		}
		if !strings.Contains(strings.Join(screenRows(a, 24), " "), want) {
			t.Fatal("wrong scope", want)
		}
		if want == "all-model" {
			screen := strings.Join(screenRows(a, 24), " ")
			if !strings.Contains(screen, "12/27 UTC") || !strings.Contains(screen, "openai") {
				t.Fatal("missing provider trend", screen)
			}
			a.screen.SetSize(32, 10)
			space := tcell.NewEventKey(tcell.KeyRune, " ", 0)
			a.keyEvent(space)
			press(tcell.KeyEnd)
			a.render()
			if !strings.Contains(strings.Join(screenRows(a, 10), " "), "openai") {
				t.Fatal("provider amounts inaccessible on a narrow screen")
			}
			a.keyEvent(space)
			a.screen.SetSize(80, 24)
			press(tcell.KeyTab)
		}
	}
	press(tcell.KeyEscape)
	if a.configPanel != nil || a.page != "chat" || a.compose.editor.String() != "" {
		t.Fatal("dashboard did not return to the draft")
	}
}

func TestUsageCompactTotalsAndPrices(t *testing.T) {
	a := screenFixture(t)
	amount := 123.456789
	p := &usagePanel{report: &model.UsageReport{
		Total:     model.TokenUsage{Input: 123456789, Output: 9876543210, Cost: &amount},
		Providers: []model.ProviderTrend{{Provider: "openai", Total: amount, Estimated: true}},
	}}
	p.report.Days[12] = model.UsageDay{Tokens: 125, Priced: true, Partial: true}
	p.report.Days[13] = model.UsageDay{Tokens: 50, Cost: amount, Priced: true}
	p.report.Providers[0].USD[13] = amount
	a.configPanel = &configPanel{usage: p}
	a.screen.SetSize(12, 4)
	a.render()
	screen := strings.Join(screenRows(a, 4), " ")
	if p.page != 0 || !strings.Contains(screen, "↑") || !strings.Contains(screen, "↓") {
		t.Fatal(screen)
	}
	a.screen.SetSize(32, 13)
	a.render()
	if screen = strings.Join(screenRows(a, 13), " "); !strings.Contains(screen, "0+") || !strings.Contains(screen, "Space") {
		t.Fatal(screen)
	}
	a.screen.SetSize(14, 12)
	a.usageKey(tcell.KeySpace)
	a.usageKey(tcell.KeyEnd)
	a.render()
	if screen = strings.Join(screenRows(a, 12), " "); !strings.Contains(screen, a.language.Amount(&amount, true)) {
		t.Fatal(screen)
	}
}
