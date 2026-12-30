// Purpose: Verify independent native calls overlap, remain bounded and preserve every result.
// Pattern: Real filesystem execution with channel-controlled concurrency.
// Usage: go test -race ./internal/agent/run -run TestParallel.
// Related: internal/agent/run/batch.go, internal/agent/run/batch_wave.go, internal/tools/local/parallel.go.
package run

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local"
)

type heldTools struct {
	*local.Executor
	entered         chan struct{}
	release         chan struct{}
	active, maximum atomic.Int32
}
type heldOperation struct {
	toolapi.Execution
	owner *heldTools
}

func (e *heldTools) Prepare(ctx context.Context, scope policy.Scope, call toolapi.Call) (toolapi.Execution, error) {
	op, err := e.Executor.Prepare(ctx, scope, call)
	if err != nil {
		return nil, err
	}
	return heldOperation{op, e}, nil
}
func (op heldOperation) Execute(ctx context.Context) (toolapi.Result, error) {
	current := op.owner.active.Add(1)
	defer op.owner.active.Add(-1)
	for old := op.owner.maximum.Load(); current > old; old = op.owner.maximum.Load() {
		if op.owner.maximum.CompareAndSwap(old, current) {
			break
		}
	}
	op.owner.entered <- struct{}{}
	select {
	case <-ctx.Done():
		return toolapi.Result{}, ctx.Err()
	case <-op.owner.release:
		return op.Execution.Execute(ctx)
	}
}

// Wait for overlap before releasing or cancelling any operation. A failed
// assertion must also release the workers before closing the executor.
func parallelBatch(t *testing.T, calls []toolapi.Call, overlap int, interrupt bool) (string, *journal) {
	t.Helper()
	r := batchRunner(t, calls)
	tools, root, j, g := r.native, r.project, r.log, r.script
	held := &heldTools{Executor: tools, entered: make(chan struct{}, len(calls)), release: make(chan struct{})}
	r.Tools = held
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	done := make(chan struct{})
	var result Result
	var err error
	go func() {
		defer close(done)
		result, err = r.Run(ctx, "Run the independent operations", func(runrecord.Event) error { return ctx.Err() })
	}()
	defer func() { cancel(); <-done }()
	for i := range overlap {
		select {
		case <-held.entered:
		case <-done:
			t.Fatalf("ended after %d starts: %v", i, err)
		case <-ctx.Done():
			t.Fatalf("only %d of %d operations overlapped", i, overlap)
		}
	}
	if interrupt {
		cancel()
	} else {
		close(held.release)
	}
	<-done
	if held.active.Load() != 0 || int(held.maximum.Load()) != overlap || result.HadToolFailure {
		t.Fatalf("active=%d peak=%d result=%+v", held.active.Load(), held.maximum.Load(), result)
	}
	if interrupt {
		if result.Status != runrecord.Interrupted || err == nil {
			t.Fatalf("cancelled: %+v %v", result, err)
		}
	} else if result.Status != runrecord.Answered || err != nil || len(g.requests) != 2 {
		t.Fatalf("result=%+v calls=%d err=%v", result, len(g.requests), err)
	}
	return root, j
}

func TestParallelBoundedExecutionAndPairedResults(t *testing.T) {
	var calls []toolapi.Call
	outside := t.TempDir()
	for i := range 18 {
		path := fmt.Sprintf("dir%d", i)
		if i >= 16 {
			path = filepath.Join(outside, path)
		}
		calls = append(calls, batchCall(fmt.Sprint(i), "create_directory", map[string]any{"path": path}))
	}
	root, j := parallelBatch(t, calls, 16, false)
	seen := make(map[string]bool)
	for _, event := range innerOutcomes(j) {
		var args struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(event.Call.Arguments, &args); err != nil || args.Path == "" || seen[args.Path] {
			t.Fatalf("invalid or repeated result: %s", event.Call.Arguments)
		}
		seen[args.Path] = true
	}
	if len(seen) != len(calls) {
		t.Fatalf("paired results=%d", len(seen))
	}
	for _, call := range calls {
		path := callText(call, "path")
		if !seen[path] {
			t.Fatalf("missing outcome for %q", path)
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

func TestParallelSerializesDependentTargets(t *testing.T) {
	calls := []toolapi.Call{
		batchCall("parent", "create_directory", map[string]any{"path": "dir"}),
		batchCall("first", "write_file", map[string]any{"path": "dir/a", "content": "one"}),
		batchCall("second", "write_file", map[string]any{"path": "dir/a", "content": "two"}),
	}
	r := batchRunner(t, calls)
	root := r.project
	result, err := r.Run(context.Background(), "create then update", emit)
	if err != nil || result.Status != runrecord.Answered {
		t.Fatalf("%+v %v", result, err)
	}
	body, err := os.ReadFile(filepath.Join(root, "dir/a"))
	if err != nil || strings.TrimSpace(string(body)) != "two" {
		t.Fatalf("%q %v", body, err)
	}
}
func TestParallelCancellationJoinsWorkersAndPairsResults(t *testing.T) {
	calls := []toolapi.Call{batchCall("a", "create_directory", map[string]any{"path": "a"}), batchCall("b", "create_directory", map[string]any{"path": "b"})}
	_, j := parallelBatch(t, calls, 2, true)
	outcomes := innerOutcomes(j)
	if len(outcomes) != 2 || outcomes[0].Kind != "tool_interrupted" || outcomes[1].Kind != "tool_interrupted" {
		t.Fatalf("cancelled calls: %+v", outcomes)
	}
}

func TestIndependentFileWritesOverlap(t *testing.T) {
	root := t.TempDir()
	calls := []toolapi.Call{batchCall("a", "write_file", map[string]any{"path": filepath.Join(root, "a"), "content": "first"}), batchCall("b", "write_file", map[string]any{"path": filepath.Join(root, "b"), "content": "second"})}
	parallelBatch(t, calls, 2, false)
	for _, call := range calls {
		path := callText(call, "path")
		if body, err := os.ReadFile(path); err != nil || string(body) != callText(call, "content") {
			t.Fatalf("%s: %q %v", path, body, err)
		}
	}
}

func TestParallelProjectSearch(t *testing.T) {
	r := batchRunner(t, nil)
	project := r.project
	if err := os.WriteFile(filepath.Join(project, "main.ts"), []byte("// run(1)\nrun(2)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`
 const [{value:literal},{value:syntax}] = await Promise.all([
   tools.io({action:"search",query:"run("}),
   tools.io({action:"search",query:"run($X)",language:"ts"})
 ])
 const hit=syntax.entries[0]
 const {value}=await tools.io({action:"read",path:hit.path,startLine:hit.line,endLine:hit.line})
 return [literal.entries.length, syntax.entries.length, syntax.truncated, value.text.trim()]
 `), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "find the actual call", emit); err != nil {
		t.Fatal(err)
	}
	if got := latestCodeOutput(g.requests[1]); !strings.Contains(got, `[2,1,false,"run(2)"]`) {
		t.Fatalf("parallel search and read: %.500s", got)
	}
}
