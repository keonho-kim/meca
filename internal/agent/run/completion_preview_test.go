// Purpose: Check asynchronous previews against the actual restored command output.
// Pattern: A real session with an externally completed process.
// Usage: go test ./internal/agent/run -run TestCompletionPreview.
// Related: internal/agent/run/command_receipt.go, internal/agent/run/commands_test.go.
package run

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/testfs"
)

func TestCompletionPreview(t *testing.T) {
	testfs.Home(t, t.TempDir())
	runner, _, _, _ := historyRunner(t)
	var paths strings.Builder
	for i := range 200 {
		fmt.Fprintf(&paths, "project/packages/src/sample-%03d.ts\n", i)
	}
	data, _ := json.Marshal(map[string]any{"command_id": "cmd_owned", "status": "exited", "exit_code": 0, "stdout": paths.String(), "stderr": "warning"})
	finished := tool.CommandCompletion{ID: "cmd_owned", CallID: "call_original", ExecutionID: "owned_execution", Command: "list", Result: tool.Result{
		Started: true, Content: data, Process: &tool.ProcessOutcome{CommandID: "cmd_owned", Command: "list", Status: "exited", ExitCode: 0},
	}}
	s := execution{runner: runner, limits: DefaultLimits(), checkpoint: record.Checkpoint{ID: "run_command", Status: record.Running, Phase: "decision"}, emit: emit}
	commands := &commandFixture{executor: &executor{}}
	if failure, err := s.commitCommand(t.Context(), commands, finished); failure != nil || err != nil {
		t.Fatal(failure, err)
	}
	s.previewCompletions(t.Context())
	message := s.context.messages[0]
	if !strings.Contains(message.Content, `"lines":200`) || !strings.Contains(message.Content, "warning") || !strings.Contains(message.Content, tool.HistoryRef(message.ResultSequence)) || len(message.Content) >= paths.Len() {
		t.Fatalf("missing preview: %.250s", message.Content)
	}
	body, err := s.history(context.Background(), fmt.Sprintf("r%d", message.ResultSequence), "", 1<<20, board.Query{})
	if err != nil || !strings.Contains(string(body), "sample-109.ts") {
		t.Fatalf("restoring output: %v %.180s", err, body)
	}
}
