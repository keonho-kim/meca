// Purpose: Verify long tool sequences end with the model's own final report.
// Pattern: Behavioral regression tests with scripted model replies.
// Usage: go test ./internal/agent/run -run TestToolSequence.
// Related: internal/agent/run/run.go, internal/agent/run/batch.go, internal/agent/run/finish.go.
package run

import (
	"context"
	"fmt"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

func TestToolSequenceKeepsModelReport(t *testing.T) {
	// Cross the former tool and model call cutoffs in the same run.
	const rounds = 129
	const final = "The completed files are preserved. Access is needed for the remaining change."
	tools, j := &executor{}, &journal{}
	r := fixture(&generator{}, tools, j)
	decisions := 0
	r.Generator = modeltest.Generator(func(_ context.Context, _ model.Request, emit func(model.Event) error) error {
		decisions++
		if decisions > rounds {
			return emit(model.Event{Delta: final, Done: true})
		}
		id := fmt.Sprint(decisions)
		calls := []tool.Call{batchCall(id, "inspect_fixture", map[string]any{"path": id})}
		if decisions == rounds-1 {
			calls = append(calls, batchCall("extra", "inspect_fixture", map[string]any{"path": "extra"}))
		}
		return emit(model.Event{Calls: modeltest.Calls(calls), Done: true})
	})
	result, err := r.Run(t.Context(), "Inspect the files", emit)
	if err != nil || result.Status != record.Answered || result.Text != final || decisions != rounds+1 || tools.executed != rounds+1 {
		t.Fatalf("result=%+v effects=%d decisions=%d err=%v", result, tools.executed, decisions, err)
	}
	if got := j.messages[len(j.messages)-1].Content; got != final {
		t.Fatalf("final report changed: %q", got)
	}
}
