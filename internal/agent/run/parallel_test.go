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

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/testfs"
	"github.com/keonho-kim/meca/internal/tools/local"
)

type parallelModel struct {
	calls    []toolapi.Call
	requests []modelapi.Request
}

func (g *parallelModel) Generate(_ context.Context, r modelapi.Request, emit func(modelapi.Event) error) error {
	g.requests = append(g.requests, r)
	if len(g.requests) == 1 {
		return emit(modelapi.Event{Calls: modeltest.Calls(g.calls), Done: true})
	}
	return emit(modelapi.Event{Delta: "Completed requested operations", Done: true})
}
func batchCall(id, name string, args map[string]any) toolapi.Call {
	body, err := json.Marshal(args)
	if err != nil {
		panic(err)
	}
	return toolapi.Call{ID: id, Name: name, Arguments: body}
}

type heldTools struct {
	*local.Executor
	entered         chan string
	release         chan struct{}
	active, maximum atomic.Int32
}
type heldOperation struct {
	toolapi.Execution
	owner *heldTools
	id    string
}

func (e *heldTools) Prepare(ctx context.Context, scope policy.Scope, call toolapi.Call) (toolapi.Execution, error) {
	op, err := e.Executor.Prepare(ctx, scope, call)
	if err != nil {
		return nil, err
	}
	return heldOperation{op, e, call.ID}, nil
}
func (op heldOperation) Execute(ctx context.Context) (toolapi.Result, error) {
	current := op.owner.active.Add(1)
	defer op.owner.active.Add(-1)
	for old := op.owner.maximum.Load(); current > old; old = op.owner.maximum.Load() {
		if op.owner.maximum.CompareAndSwap(old, current) {
			break
		}
	}
	op.owner.entered <- op.id
	select {
	case <-ctx.Done():
		return toolapi.Result{}, ctx.Err()
	case <-op.owner.release:
		return op.Execution.Execute(ctx)
	}
}
func realBatchRunner(t *testing.T, calls []toolapi.Call) (Runner, *local.Executor, string, *journal, *parallelModel) {
	t.Helper()
	root, home := t.TempDir(), t.TempDir()
	tools, err := local.NewExecutor(root, home, filepath.Join(home, ".meca"), func(s string) string { return s }, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tools.Close(); err != nil {
			t.Error(err)
		}
	})
	j, g := &journal{}, &parallelModel{calls: calls}
	r := fixture(&generator{}, &executor{}, j)
	r.Tools, r.Generator = tools, g
	r.Scope = policy.System
	return r, tools, root, j, g
}
func TestParallelBoundedExecutionAndPairedResults(t *testing.T) {
	var calls []toolapi.Call
	for i := 0; i < 18; i++ {
		calls = append(calls, batchCall(fmt.Sprint(i), "create_directory", map[string]any{"path": fmt.Sprintf("dir%d", i)}))
	}
	r, tools, root, j, model := realBatchRunner(t, calls)
	held := &heldTools{Executor: tools, entered: make(chan string, 18), release: make(chan struct{})}
	r.Tools = held
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	done := make(chan struct{})
	var result Result
	var runErr error
	go func() { defer close(done); result, runErr = r.Run(ctx, "create eighteen directories", emit) }()
	t.Cleanup(func() { cancel(); <-done })
	for i := 0; i < 16; i++ {
		select {
		case <-held.entered:
		case <-ctx.Done():
			t.Fatal("sixteen operations did not overlap")
		}
	}
	close(held.release)
	<-done
	if runErr != nil || result.Status != runrecord.Answered || held.maximum.Load() != 16 {
		t.Fatalf("%+v active max=%d err=%v", result, held.maximum.Load(), runErr)
	}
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
	if len(model.requests) != 2 {
		t.Fatalf("unexpected main model calls: %d", len(model.requests))
	}
	if len(seen) != 18 {
		t.Fatalf("paired results=%d", len(seen))
	}
	for i := 0; i < 18; i++ {
		if !seen[fmt.Sprintf("dir%d", i)] {
			t.Fatal("completed directory lost its result", i)
		}
		if _, err := os.Stat(filepath.Join(root, fmt.Sprintf("dir%d", i))); err != nil {
			t.Fatal(err)
		}
	}
}
func TestParallelSerializesDependentTargets(t *testing.T) {
	calls := []toolapi.Call{
		batchCall("parent", "create_directory", map[string]any{"path": "dir"}),
		batchCall("first", "write_file", map[string]any{"path": "dir/a", "content": "one"}),
		batchCall("second", "write_file", map[string]any{"path": "dir/a", "content": "two"}),
	}
	r, _, root, _, _ := realBatchRunner(t, calls)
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
	r, tools, _, j, _ := realBatchRunner(t, calls)
	held := &heldTools{Executor: tools, entered: make(chan string, 2), release: make(chan struct{})}
	r.Tools = held
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	done := make(chan struct{})
	var result Result
	var runErr error
	go func() {
		defer close(done)
		result, runErr = r.Run(ctx, "create two directories", func(runrecord.Event) error { return ctx.Err() })
	}()
	t.Cleanup(func() { cancel(); <-done })
	for i := 0; i < 2; i++ {
		select {
		case <-held.entered:
		case <-ctx.Done():
			t.Fatal("workers did not start")
		}
	}
	cancel()
	<-done
	if runErr == nil || result.Status != runrecord.Interrupted || held.active.Load() != 0 {
		t.Fatalf("%+v active=%d %v", result, held.active.Load(), runErr)
	}
	outcomes := innerOutcomes(j)
	if len(outcomes) != 2 || outcomes[0].Kind != "tool_interrupted" || outcomes[1].Kind != "tool_interrupted" || result.HadToolFailure {
		t.Fatalf("cancelled calls: %+v, failed=%t", outcomes, result.HadToolFailure)
	}
}

func TestParallelDirectoryCreationRecordsBothOutcomes(t *testing.T) {
	root := t.TempDir()
	calls := []toolapi.Call{batchCall("a", "create_directory", map[string]any{"path": filepath.Join(root, "a")}), batchCall("b", "create_directory", map[string]any{"path": filepath.Join(root, "b")})}
	r, _, _, j, _ := realBatchRunner(t, calls)
	result, err := r.Run(t.Context(), "create both", emit)
	if err != nil || result.Status != runrecord.Answered {
		t.Fatal(result, err)
	}
	for _, name := range []string{"a", "b"} {
		if info, err := os.Stat(filepath.Join(root, name)); err != nil || !info.IsDir() {
			t.Fatal(name, err)
		}
	}
	if count := len(innerOutcomes(j)); count != 2 {
		t.Fatal("directory outcomes lost", count)
	}
}

func TestIndependentFileWritesOverlap(t *testing.T) {
	root := t.TempDir()
	calls := []toolapi.Call{batchCall("a", "write_file", map[string]any{"path": filepath.Join(root, "a"), "content": "first"}), batchCall("b", "write_file", map[string]any{"path": filepath.Join(root, "b"), "content": "second"})}
	r, tools, _, _, _ := realBatchRunner(t, calls)

	held := &heldTools{Executor: tools, entered: make(chan string, 2), release: make(chan struct{})}
	r.Tools = held
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	done := make(chan struct{})
	var result Result
	var runErr error
	go func() {
		defer close(done)
		result, runErr = r.Run(ctx, "write both files", emit)
	}()
	t.Cleanup(func() { cancel(); <-done })
	for i := 0; i < 2; i++ {
		select {
		case <-held.entered:
		case <-ctx.Done():
			t.Fatal("writes did not overlap")
		}
	}
	close(held.release)
	<-done
	if runErr != nil || result.Status != runrecord.Answered || held.maximum.Load() != 2 {
		t.Fatalf("%+v concurrent=%d %v", result, held.maximum.Load(), runErr)
	}
	for _, name := range []string{"a", "b"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestParallelProjectSearch(t *testing.T) {
	testfs.Home(t, t.TempDir())
	r, _, project, _, _ := realBatchRunner(t, nil)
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
