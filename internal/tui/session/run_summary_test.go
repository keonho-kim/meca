// Purpose: Verify completion measurements follow the response and can be copied.
// Pattern: Virtual terminal contract tests.
// Usage: go test ./internal/tui/session -run TestRunSummary.
// Related: internal/tui/session/runtime_events.go, internal/tui/session/worker_result.go, internal/tui/transcript/run_summary.go.
package session

import (
	"context"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/locale"
)

func TestRunSummaryPlacementAndCopy(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.work.state = workerAgent
	a.chat.tokenTotal = modelapi.TokenUsage{Input: 9999, Output: 8888}
	a.receiveRuntime(&runrecord.Event{Kind: "response", Text: "Finished the requested work."})
	a.receiveRuntime(&runrecord.Event{Statistics: &runrecord.Statistics{ElapsedMillis: 3723000, GenerationMillis: 4000, Usage: &modelapi.TokenUsage{Input: 120, Output: 20}}})
	if len(a.chat.output.Blocks) != 1 {
		t.Fatal("completion line displayed before worker finished")
	}
	a.receive(notice{Done: true, RunStatus: runrecord.Answered})
	if len(a.chat.output.Blocks) != 2 || a.chat.runSummary != nil {
		t.Fatal("completion line missing, duplicated or retained")
	}
	want := "Worked for 01:02:03 | INPUT 120 | OUTPUT 20 | TPS 5.0"
	a.screen.SetSize(120, 24)
	a.render()
	x, y := -1, -1
	for row := 1; row < a.inputRegion.y; row++ {
		if start := strings.Index(screenLine(a.screen, row, 120), want); start >= 0 {
			x = start
			y = row
			break
		}
	}
	if y <= 1 {
		t.Fatal("completion line not below the response")
	}
	drag(a, x, y, x+len(want)-1, y)
	if got := a.textSelection.Text(); got != want {
		t.Fatalf("summary copy=%q", got)
	}
}

func TestRunSummaryFollowsInterruptedDraft(t *testing.T) {
	a := screenFixture(t)
	a.work.state = workerAgentStopping
	a.receiveRuntime(&runrecord.Event{Kind: "stream", Text: "partial answer", Thinking: "partial reasoning"})
	a.receiveRuntime(&runrecord.Event{Statistics: &runrecord.Statistics{ElapsedMillis: 1000}})
	a.receive(notice{Done: true, RunStatus: runrecord.Interrupted, Err: context.Canceled})
	if len(a.chat.output.Blocks) != 3 || !a.chat.output.Blocks[1].Markdown || a.chat.runSummary != nil {
		t.Fatalf("interrupted response ordering: %+v", a.chat.output.Blocks)
	}
	if strings.TrimSpace(a.chat.output.Blocks[1].Text) != "partial answer" || !strings.Contains(a.chat.output.Blocks[2].Text, "입력 — | 출력 —") {
		t.Fatal("partial response or unreported usage lost")
	}
	a.receive(notice{Done: true})
	if len(a.chat.output.Blocks) != 3 {
		t.Fatal("later worker reused the previous summary")
	}
}
