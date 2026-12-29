// Purpose: Verify reported costs survive provider changes and zero is distinct from missing.
// Pattern: Virtual terminal contract tests.
// Usage: go test ./internal/tui/session -run TestCost.
// Related: internal/tui/session/tokens.go, internal/tui/view/tokens.go.
package session

import (
	"encoding/json"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

func TestCostHeaderSnapshotsAndProviderSwitch(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.connection.selection.Connection.Kind = connection.OpenRouter
	a.screen.SetSize(140, 24)
	a.render()
	if line := screenLine(a.screen, 0, 140); strings.Contains(line, "TOTAL COST") {
		t.Fatal(line)
	}
	a.chat.measurements.LastContext = &modelapi.ContextMeasurement{Input: 20, Window: 100, Source: "usage"}
	a.chat.tokenTotal = modelapi.TokenUsage{Input: 40, Output: 10, Cost: new(0.005)}
	for _, page := range []string{"chat", "files"} {
		a.page = page
		a.render()
		if line := screenLine(a.screen, 0, 140); !strings.Contains(line, "CTX 20.0%") || !strings.Contains(line, "Σ INPUT 40 · OUTPUT 10 · TOTAL COST $0.005") {
			t.Fatalf("%s: %s", page, line)
		}
	}
	a.language = locale.Korean
	a.render()
	if line := screenLine(a.screen, 0, 140); !strings.Contains(line, "입력 40 · 출력 10 · 총 비용 $0.005") {
		t.Fatal(line)
	}
	a.connection.selection.Connection.Kind = connection.VLLM
	a.render()
	if line := screenLine(a.screen, 0, 140); !strings.Contains(line, "$0.005") {
		t.Fatal("switching providers lost reported costs: " + line)
	}
}

func TestCostFreeCallAndNarrowCompression(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.connection.selection.Connection.Kind = connection.OpenRouter
	a.screen.SetSize(140, 24)
	var usage modelapi.TokenUsage
	if err := json.Unmarshal([]byte(`{"input":20,"output":5,"cost":0}`), &usage); err != nil {
		t.Fatal(err)
	}
	a.chat.tokenTotal = usage
	a.render()
	if line := screenLine(a.screen, 0, 140); !strings.Contains(line, "TOTAL COST $0") {
		t.Fatal(line)
	}
	a.screen.SetSize(32, 12)
	a.receiveRuntime(&runrecord.Event{Kind: "compaction_started"})
	a.render()
	if line := screenLine(a.screen, 0, 32); !strings.Contains(line, "Compress Memory") {
		t.Fatal("cost hid the compression indicator: " + line)
	}
}

func TestChatCacheShareRequiresMeasuredInput(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.screen.SetSize(100, 16)
	a.chat.tokenTotal = modelapi.TokenUsage{Input: 400, Output: 20, CacheRead: 200}
	for _, measured := range []int64{0, 200, 400} {
		a.chat.tokenTotal.Breakdown.MeasuredInput = measured
		a.render()
		line := screenLine(a.screen, a.inputRegion.y-1, 100)
		if strings.Contains(line, "Cache hit") != (measured == 400) || measured == 400 && !strings.Contains(line, "50.0%") {
			t.Fatalf("cache share for %d measured tokens: %s", measured, line)
		}
	}
}
