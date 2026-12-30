// Purpose: Verify that overlapping target aliases block execution after preparation.
// Pattern: Controlled filesystem mutation at the preparation boundary.
// Usage: go test -race ./internal/agent/run -run TestParallelRechecksAliasesAfterPreparation.
// Related: internal/agent/run/batch_wave.go, internal/tools/local/parallel.go.
package run

import (
	"context"
	tool "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local"
	"os"
	"path/filepath"
	"testing"
)

type aliasChangeTools struct {
	*local.Executor
	prepared int
	change   func() error
}

func (e *aliasChangeTools) Prepare(ctx context.Context, scope policy.Scope, call tool.Call) (tool.Execution, error) {
	op, err := e.Executor.Prepare(ctx, scope, call)
	if err != nil {
		return nil, err
	}
	e.prepared++
	if e.prepared == 2 {
		if err := e.change(); err != nil {
			tool.Release(op)
			return nil, err
		}
	}
	return op, nil
}
func (e *aliasChangeTools) ParallelBatch(ctx context.Context, scope policy.Scope, active, calls []tool.Call, maximum int) (tool.BatchPlan, error) {
	plan, err := e.Executor.ParallelBatch(ctx, scope, active, calls, maximum)
	plan.PreparationConcurrency = 1
	return plan, err
}
func TestParallelRechecksAliasesAfterPreparation(t *testing.T) {
	root := t.TempDir()
	first, second := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	calls := []tool.Call{batchCall("a", "write_file", map[string]any{"path": first, "content": "changed"}), batchCall("b", "write_file", map[string]any{"path": second, "content": "changed"})}
	r := batchRunner(t, calls)
	native := r.native
	r.Tools = &aliasChangeTools{Executor: native, change: func() error {
		if err := os.Remove(second); err != nil {
			return err
		}
		return os.Link(first, second)
	}}
	result, err := r.Run(t.Context(), "Update both files", emit)
	if err != nil || !result.HadToolFailure {
		t.Fatal(result, err)
	}
	for _, path := range []string{first, second} {
		body, err := os.ReadFile(path)
		if err != nil || string(body) != "original" {
			t.Fatal("stale aliases executed", string(body), err)
		}
	}
}
