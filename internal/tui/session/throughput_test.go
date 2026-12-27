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
	text := strings.Join(screenRows(a, 24), " ")
	for _, part := range []string{a.language.Format("%s %d", a.language.Text("INPUT"), 123656), a.language.Format("%s %d", a.language.Text("OUTPUT"), 12405), "30.0", "$0.002"} {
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
		return model.UsageReport{Through: time.Now(), Total: model.TokenUsage{Cost: new(1.5), Costs: []model.ModelCost{{Provider: "openai", Model: name, USD: 1.5, Estimated: true}}}}, nil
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
		if !strings.Contains(strings.Join(screenRows(a, 24), " "), want) {
			t.Fatal("wrong scope", want)
		}
		if want == "all-model" {
			press(tcell.KeyTab)
		}
	}
	press(tcell.KeyEscape)
	if a.configPanel != nil || a.page != "chat" || a.compose.editor.String() != "" {
		t.Fatal("dashboard did not return to the draft")
	}
}
