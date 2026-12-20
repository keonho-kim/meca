// Purpose: Verify report-only exits respect cancellation and persistence failures.
// Pattern: Scripted terminal transition tests.
// Usage: go test ./internal/agent/run -run TestFinalReport.
// Related: internal/agent/run/settle.go, internal/agent/run/run.go.
package run

import (
	"context"
	"errors"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func TestFinalReportCancellationDoesNotGenerateFallback(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	g := &generator{replies: []string{nativeCall("write_file", map[string]any{"path": "a", "content": ""}), "partial report"}, cancelAt: 2, cancel: cancel}
	result, err := fixture(g, &executor{}, &journal{}).Run(ctx, "create a", emit)
	if !errors.Is(err, context.Canceled) || result.Status != runrecord.Interrupted {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestFinalReportPreservesRuntimeDeliveryFailure(t *testing.T) {
	g := &generator{replies: []string{nativeCall("write_file", map[string]any{"path": "a", "content": ""}), "report"}}
	sentinel := errors.New("UI delivery failed")
	result, err := fixture(g, &executor{}, &journal{}).Run(context.Background(), "create a", func(e runrecord.Event) error {
		if e.Kind == "stream" && len(g.requests) == 1 {
			return sentinel
		}
		return nil
	})
	if !errors.Is(err, sentinel) || result.Status != runrecord.Stopped {
		t.Fatalf("hidden runtime error: %+v %v", result, err)
	}
}
