// Purpose: Verify ordered ready results become visible before unrelated parallel work finishes.
// Pattern: Channel-controlled fork/join regression test.
// Usage: go test -race ./internal/agent/run -run TestParallelPublishesReadyResults.
// Related: internal/agent/run/batch_wave.go, internal/agent/run/parallel_test.go.
package run

import (
	"context"
	"testing"
	"time"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local"
)

type progressTools struct {
	*local.Executor
	release chan struct{}
}

type progressOperation struct {
	toolapi.Execution
	release <-chan struct{}
}

func (e *progressTools) Prepare(ctx context.Context, scope policy.Scope, call toolapi.Call) (toolapi.Execution, error) {
	op, err := e.Executor.Prepare(ctx, scope, call)
	if err == nil && callText(call, "command") == "printf checks-finished" {
		return progressOperation{op, e.release}, nil
	}
	return op, err
}

func (op progressOperation) Execute(ctx context.Context) (toolapi.Result, error) {
	select {
	case <-op.release:
		return op.Execution.Execute(ctx)
	case <-ctx.Done():
		return toolapi.Result{}, ctx.Err()
	}
}

func TestParallelPublishesReadyResults(t *testing.T) {
	calls := []toolapi.Call{
		batchCall("read", "execute_command", map[string]any{"command": "printf document-read"}),
		batchCall("checks", "execute_command", map[string]any{"command": "printf checks-finished"}),
	}
	r := batchRunner(t, calls)
	tools, journal := r.native, r.log
	held := &progressTools{Executor: tools, release: make(chan struct{})}
	r.Tools = held
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	visible := false
	batch := ""
	counts := map[string]int{}
	result, err := r.Run(ctx, "read documents and run checks independently", func(event runrecord.Event) error {
		if event.Call != nil && event.Call.ParentExecutionID != "" && (event.Kind == "tool_started" || event.Kind == "tool_succeeded") {
			if batch == "" {
				batch = event.Call.BatchID
			}
			if batch == "" || event.Call.BatchID != batch {
				t.Fatal("parallel lifecycle lost its shared batch identity")
			}
			counts[event.Kind]++
		}
		if event.Kind == "tool_succeeded" && event.Call != nil && event.Call.Name == "execute_command" && callText(*event.Call, "command") == "printf document-read" && !visible {
			visible = true
			close(held.release)
		}
		return nil
	})
	if err != nil || result.Status != runrecord.Answered || !visible || ctx.Err() != nil {
		t.Fatalf("first result waited for its blocked sibling: result=%+v visible=%v error=%v", result, visible, err)
	}
	if counts["tool_started"] != 2 || counts["tool_succeeded"] != 2 {
		t.Fatal(counts)
	}
	var paired []string
	for _, event := range innerOutcomes(journal) {
		paired = append(paired, callText(*event.Call, "command"))
	}
	if len(paired) != 2 || paired[0] != "printf document-read" || paired[1] != "printf checks-finished" {
		t.Fatalf("native result order changed: %v", paired)
	}
}
