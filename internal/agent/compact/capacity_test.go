// Purpose: Verify compaction input capacity and byte estimates.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/agent/compact.
// Related: internal/agent/compact/usage.go, internal/agent/compact/summarize.go.
package compact

import (
	"context"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
)

func TestCapacityLargeInstructionsAndSummary(t *testing.T) {
	repo := &repository{mark: Watermark{Tokens: 245760, Usage: 1, Timeline: 1}, records: []Record{{Sequence: 1, Role: "user", Text: strings.Repeat("x", 70*1024)}}}
	c := Controller{ContextWindow: 256 << 10, Repository: repo, Session: "s", Model: "m", Prompt: prompt.Defaults().Compaction, Settings: Defaults(), Redact: func(s string) string { return s }}
	output := strings.Repeat("detail ", 4000)
	calls := 0
	changed, err := c.Refresh(context.Background(), modelapi.InputBudget{}, nil, func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
		calls++
		return emit(modelapi.Event{Delta: output, Done: true})
	})
	if err != nil || !changed || calls != 1 || repo.memory.Markdown != output {
		t.Fatalf("changed=%v calls=%d error=%v", changed, calls, err)
	}
}

func TestCompactionByteEstimate(t *testing.T) {
	for _, tc := range []struct{ bytes, tokens int64 }{{0, 0}, {1, 1}, {3, 1}, {4, 2}, {600000, 200000}} {
		count := EstimateBytes(tc.bytes)
		if count.Amount != tc.tokens || !count.Estimated || count.Kind != "request" {
			t.Fatalf("%d: %+v", tc.bytes, count)
		}
	}
}
