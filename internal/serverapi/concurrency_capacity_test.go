// Purpose: Verify task admission above eight while local model calls queue independently.
// Pattern: Channel-controlled native execution and wire contract tests.
// Usage: go test -race ./internal/serverapi -run 'TestConcurrentTasksAboveEight|TestConcurrencyState'.
// Related: internal/commands/server/service.go, internal/commands/server/task_registry.go, api/meca/v1/state.proto.
package serverapi

import (
	"context"
	"fmt"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
)

func TestConcurrentTasksAboveEightHonorConfiguredCapacity(t *testing.T) {
	const limit = 9
	release := make(chan struct{})
	f := newFixture(t, modeltest.Generator(func(ctx context.Context, _ model.Request, emit func(model.Event) error) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
			return emit(model.Event{Delta: "done", Done: true})
		}
	}), limit)
	var tasks []receipt.Task
	for i := range limit {
		task, _ := startNativeTask(t, f, fmt.Sprintf("parallel-%d", i), "wait")
		tasks = append(tasks, task)
	}
	ctx := deadline(t)
	state := f.app.State()
	if state.Concurrency != limit || len(state.Tasks) != limit {
		t.Fatal("configured tasks were not running", state.Concurrency, len(state.Tasks))
	}
	if _, err := f.app.Start(ctx, state.Session.ID, "capacity-overflow", "wait"); faults.Code(err) != diagcatalog.ResourceExhausted {
		t.Fatal("operator limit was ignored", err)
	}
	close(release)
	for _, task := range tasks {
		if result := waitNativeTask(t, ctx, f.app, task.ID, state.Cursor); result.Status != "answered" {
			t.Fatal(result.Status, result.Error)
		}
	}
}

func TestConcurrencyStatePreservesNativeIntegerRange(t *testing.T) {
	limit := int(^uint(0) >> 1)
	f := newFixture(t, idleGenerator, limit)
	state := snapshot(f.app.State())
	if int64(state.GetConcurrency()) != int64(limit) {
		t.Fatal("state truncated configured concurrency", state.GetConcurrency(), limit)
	}
	body, err := protojson.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var restored v1.Snapshot
	if err := protojson.Unmarshal(body, &restored); err != nil || restored.GetConcurrency() != int64(limit) {
		t.Fatal("wire response changed concurrency", restored.GetConcurrency(), err)
	}
}
