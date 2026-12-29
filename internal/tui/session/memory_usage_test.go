// Purpose: Verify localized memory labels and unavailable readings.
// Pattern: Terminal behavior tests with a controlled native-reader boundary.
// Usage: go test ./internal/tui/session -run TestMemory.
// Related: internal/tui/session/memory_usage.go, internal/tui/session/event_loop.go, internal/tui/view/memory.go.
package session

import (
	"errors"
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

func TestMemoryLanguageChangeRefreshesLabel(t *testing.T) {
	a := screenFixture(t)
	a.memory.read = func() (uint64, error) { return 42 << 20, nil }
	a.memory.sample(a.language)
	next := a.opts.Config
	next.Language = config.LanguageFrench
	a.receiveLanguageSave(&languageSaveResult{config: &next, language: locale.French})
	a.render()
	if !strings.Contains(screenLine(a.screen, 0, 80), "MÉM 42,0 MiB") {
		t.Fatal("unchanged RSS retained its previous language", screenLine(a.screen, 0, 80))
	}
}

func TestMemoryCounterPlacementAcrossScreens(t *testing.T) {
	a := screenFixture(t)
	a.memory.read = func() (uint64, error) { return 42 << 20, nil }
	a.memory.sample(a.language)
	for _, page := range []string{"chat", "files", "skills", "mcp"} {
		a.page = page
		a.render()
		line := screenLine(a.screen, 0, 80)
		if !strings.Contains(line, "MEM 42.0 MiB · Σ 입력 0 · 출력 0") {
			t.Fatalf("%s header=%q", page, line)
		}
	}
	a.page = "chat"
	a.work.state = workerAgent
	a.receiveRuntime(&runrecord.Event{Kind: "compaction_started"})
	a.render()
	if line := screenLine(a.screen, 0, 80); !strings.Contains(line, a.language.Text("Compress Memory")) || !strings.Contains(line, "MEM 42.0 MiB") {
		t.Fatalf("compression or memory disappeared: %q", line)
	}
	a.screen.SetSize(32, 12)
	a.render()
	if line := screenLine(a.screen, 0, 32); !strings.Contains(line, a.language.Text("Compress Memory")) || strings.Contains(line, "MEM.") {
		t.Fatalf("narrow header lost the compression indicator: %q", line)
	}
	a.work.state = workerIdle
	a.resetIndicators()
	a.render()
	if line := screenLine(a.screen, 0, 32); !strings.HasSuffix(line, "입력 0 · 출력 0") || strings.Contains(line, "MEM.") {
		t.Fatalf("narrow header overlapped existing counters: %q", line)
	}
}

func TestMemoryReadFailureReplacesStaleValue(t *testing.T) {
	a := screenFixture(t)
	a.memory.read = func() (uint64, error) { return 42 << 20, nil }
	a.memory.sample(a.language)
	a.memory.read = func() (uint64, error) { return 0, errors.New("unavailable") }
	a.memory.sample(a.language)
	a.render()
	if line := screenLine(a.screen, 0, 80); !strings.Contains(line, "MEM —") || strings.Contains(line, "42.0 MiB") {
		t.Fatal(line)
	}
}
