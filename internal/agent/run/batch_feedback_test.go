// Purpose: Verify instruction changes stop stale file mutations.
// Pattern: Scripted runtime lifecycle regressions.
// Usage: Runtime tests inspect paired replies and actual execution records.
// Related: internal/agent/run/batch_feedback.go, internal/agent/run/execution_result.go.
package run

import (
	"context"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func TestInstructionGuardRecordsNoFileMutation(t *testing.T) {
	g := &generator{replies: []string{nativeCall("write_file", map[string]any{"path": "file", "content": "obsolete"}), "Preserved existing files"}}
	tools := &executor{outcomes: []tool.Result{{Failed: true, Failure: faults.NewInstructionChanged()}}}
	j := &journal{}
	r := fixture(g, tools, j)
	if _, err := r.Run(context.Background(), "Update file", emit); err != nil {
		t.Fatal(err)
	}
	for _, event := range j.events {
		if op := event.Operation; op != nil && op.Failure != nil && op.Failure.Code == diagcatalog.InstructionChanged {
			if op.Started || len(op.Changes) != 0 {
				t.Fatal("instruction rejection was recorded as a mutation", op)
			}
			return
		}
	}
	t.Fatal("instruction rejection was not preserved")
}
