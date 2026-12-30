// Purpose: Verify candidate preparation stays bounded, joined and non-executing on failure.
// Pattern: Channel-controlled runtime integration tests.
// Usage: Run with the race detector for the file preparation boundary.
// Related: internal/agent/run/batch_prepare.go, internal/tools/local/parallel.go.
package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local"
)

type preparingTools struct {
	*local.Executor
	entered         chan string
	release         chan struct{}
	active, maximum atomic.Int32
	fail            bool
}

func (e *preparingTools) Prepare(ctx context.Context, scope policy.Scope, call toolapi.Call) (toolapi.Execution, error) {
	active := e.active.Add(1)
	defer e.active.Add(-1)
	for old := e.maximum.Load(); active > old; old = e.maximum.Load() {
		if e.maximum.CompareAndSwap(old, active) {
			break
		}
	}
	e.entered <- call.ID
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-e.release:
	}
	path := callText(call, "path")
	if e.fail && (path == "file1" || path == "file3") {
		return nil, fmt.Errorf("invalid candidate %s", path)
	}
	return e.Executor.Prepare(ctx, scope, call)
}

func TestParallelPreparationBoundsFailureAndCancellation(t *testing.T) {
	for _, mode := range []string{"success", "failure", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			var calls []toolapi.Call
			for i := range 8 {
				calls = append(calls, batchCall(fmt.Sprint(i), "write_file", map[string]any{"path": fmt.Sprintf("file%d", i), "content": "body"}))
			}
			r := batchRunner(t, calls)
			tools, root, journal := r.native, r.project, r.log
			preparing := &preparingTools{Executor: tools, entered: make(chan string, 8), release: make(chan struct{}), fail: mode == "failure"}
			r.Tools = preparing
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			done := make(chan struct{})
			var runErr error
			go func() { defer close(done); _, runErr = r.Run(ctx, "create files", emit) }()
			t.Cleanup(func() { cancel(); <-done })
			for range 4 {
				select {
				case <-preparing.entered:
				case <-ctx.Done():
					t.Fatal("preparation did not overlap")
				}
			}
			if mode == "cancel" {
				cancel()
			} else {
				close(preparing.release)
			}
			<-done
			err := runErr
			cancel()
			if mode == "cancel" {
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("cancellation: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if preparing.active.Load() != 0 || preparing.maximum.Load() != 4 {
				t.Fatal("preparation workers escaped their bound or lifetime")
			}
			for i := range calls {
				_, err := os.Stat(filepath.Join(root, fmt.Sprintf("file%d", i)))
				if (err == nil) != (mode == "success") {
					t.Fatalf("unexpected effect in %s: %v", mode, err)
				}
			}
			if mode == "failure" {
				failed := ""
				for _, event := range journal.events {
					if event.Kind == "tool_failed" && event.Call != nil && event.Call.ParentExecutionID != "" && callText(*event.Call, "path") == "file1" && strings.Contains(event.Text, "invalid candidate file1") {
						failed = "file1"
					}
				}
				if failed != "file1" {
					t.Fatal("failure selection lost call order")
				}
			}
		})
	}
}
