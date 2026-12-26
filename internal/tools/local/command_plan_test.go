// Purpose: Size native command waves from actual remaining owned capacity.
// Pattern: Real registry admission.
// Usage: go test ./internal/tools/local.
// Related: internal/tools/local/parallel.go, internal/tools/local/command_capture.go.
package local

import (
	"os"
	"testing"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local/process"
)

func TestCommandWaveUsesRemainingCapacity(t *testing.T) {
	e, _ := testExecutor(t)
	e.BeginCommands(t.Context())
	defer e.StopCommands()
	for range process.MaxActive - 1 {
		if _, err := e.commands.Start(t.Context(), process.Command{Directory: e.project, Text: "sleep 60", Env: os.Environ()}, process.CallIdentity{CallID: "active"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	var calls []toolapi.Call
	for range process.MaxActive {
		calls = append(calls, call("execute_command", `{"command":"printf next"}`))
	}
	plan, err := e.ParallelBatch(t.Context(), policy.System, nil, calls, 16)
	if err != nil || plan.Count != 1 {
		t.Fatal("planned more commands than the remaining capacity", plan, err)
	}
}
