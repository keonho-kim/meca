// Purpose: Exercise native command start, non-destructive waiting, result reuse and cancellation.
// Pattern: Owned command tool integration tests.
// Usage: go test -race ./internal/tools/local -run TestOwnedCommand.
// Related: internal/tools/local/commands.go, internal/tools/local/command_archive.go.
package local

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

func commandTool(t *testing.T, e *Executor, name string, args any) toolapi.Result {
	t.Helper()
	body, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	op, err := e.Prepare(context.Background(), policy.System, call(name, string(body)))
	if err != nil {
		t.Fatal(err)
	}
	result, err := op.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestCommandScratchBelongsToRun(t *testing.T) {
	e, _ := testExecutor(t)
	e.BeginCommands(t.Context())
	defer e.StopCommands()
	result := commandTool(t, e, "execute_command", map[string]any{"command": `test -n "$MECA_SCRATCH" && touch "$MECA_SCRATCH/file"`})
	file := filepath.Join(e.artifacts, "scratch", "file")
	if _, err := os.Stat(file); err != nil || result.Failed {
		t.Fatal(err, result.Summary)
	}
	if err := e.EndObservations(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("scratch survived completion", err)
	}
}

func TestOwnedCommandWaitAndCollect(t *testing.T) {
	e, root := testExecutor(t)
	e.commandWait = time.Millisecond
	e.BeginCommands(context.Background())
	defer e.StopCommands()
	result := commandTool(t, e, "execute_command", map[string]any{"command": "printf begin; while [ ! -f release ]; do sleep 0.02; done; printf finished"})
	if result.Failed || result.Process == nil || !toolapi.CommandActive(result.Process.Status) {
		t.Fatalf("running marked failed: %+v", result)
	}
	id := result.Process.CommandID
	var fields map[string]json.RawMessage
	if json.Unmarshal(result.Content, &fields) != nil || fields["ExitCode"] != nil {
		t.Fatal("running command has an exit code")
	}
	wait := commandTool(t, e, "wait_command", map[string]any{"command_id": id, "wait_seconds": 0})
	if wait.Process.Status != "running" {
		t.Fatal("poll cancelled the command")
	}
	if _, err := e.Prepare(context.Background(), policy.System, call("write_file", `{"path":"unsafe","content":"x"}`)); err == nil {
		t.Fatal("file mutation overlapped active command")
	}
	if err := os.WriteFile(filepath.Join(root, "release"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	final := commandTool(t, e, "wait_command", map[string]any{"command_id": id, "wait_seconds": 5})
	if final.Failed || final.Process.Status != "exited" || final.Process.ExitCode != 0 {
		t.Fatalf("terminal result %+v", final)
	}
	var output struct{ Stdout string }
	if json.Unmarshal(final.Content, &output) != nil || output.Stdout != "beginfinished" {
		t.Fatalf("lost output %s", final.Content)
	}
	again := commandTool(t, e, "wait_command", map[string]any{"command_id": id, "wait_seconds": 0})
	if again.Process.Status != "exited" {
		t.Fatal("collected result became inaccessible")
	}
}

func TestSessionOwnsKeptCommandsAcrossRequests(t *testing.T) {
	owner, _ := testExecutor(t)
	worker, _ := testExecutor(t)
	worker.commands.Services = owner.Services()
	ctx, cancel := context.WithCancel(t.Context())
	worker.BeginCommands(ctx)
	started := commandTool(t, worker, "execute_command", map[string]any{"command": "while :; do sleep 1; done", "wait_seconds": 0})
	id := started.Process.CommandID
	commandTool(t, worker, "keep_command", map[string]any{"command_id": id})
	cancel()
	worker.StopCommands()
	if worker.HasCommands() || !owner.HasKeptCommands() {
		t.Fatal("command ownership was not transferred")
	}
	owner.BeginCommands(t.Context())
	defer owner.StopCommands()
	var list struct{ Runs []toolapi.CommandRun }
	body := commandTool(t, owner, "list_command_runs", map[string]any{}).Content
	if err := json.Unmarshal(body, &list); err != nil || len(list.Runs) != 1 || !list.Runs[0].Kept || list.Runs[0].ID != id {
		t.Fatal(string(body), err)
	}
	commandTool(t, owner, "cancel_command", map[string]any{"command_id": id})
	if owner.HasKeptCommands() {
		t.Fatal("kept command outlived explicit cancellation")
	}
}

func TestOwnedCommandCancelAndUnknownIDs(t *testing.T) {
	e, _ := testExecutor(t)
	e.commandWait = time.Millisecond
	e.BeginCommands(context.Background())
	defer e.StopCommands()
	started := commandTool(t, e, "execute_command", map[string]any{"command": "sleep 60"})
	id := started.Process.CommandID
	cancelled := commandTool(t, e, "cancel_command", map[string]any{"command_id": id})
	if cancelled.Failed || cancelled.Process.Status != "interrupted" {
		t.Fatalf("cancel failed %+v", cancelled)
	}
	again := commandTool(t, e, "cancel_command", map[string]any{"command_id": id})
	if again.Process.Status != "interrupted" {
		t.Fatal("cancel was not idempotent")
	}
	for _, id := range []string{"1", "../owner.lock", "cmd_other_session"} {
		body, _ := json.Marshal(map[string]any{"command_id": id, "wait_seconds": 0})
		op, err := e.Prepare(context.Background(), policy.System, call("wait_command", string(body)))
		if err == nil {
			_, err = op.Execute(context.Background())
		}
		if err == nil {
			t.Fatalf("accepted external identity %q", id)
		}
	}
}

func TestOwnedCommandSilentOutputIsUnknown(t *testing.T) {
	e, _ := testExecutor(t)
	e.commandWait = time.Millisecond
	e.BeginCommands(context.Background())
	defer e.StopCommands()
	result := commandTool(t, e, "execute_command", map[string]any{"command": "sleep 60"})
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(result.Content, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["last_output_millis"]) != "null" {
		t.Fatalf("silent tool response invented an output timestamp: %s", result.Content)
	}
	runs := e.CommandActivity()
	if len(runs) != 1 || runs[0].LastOutputMillis != nil {
		t.Fatalf("silent live command invented an output timestamp: %+v", runs)
	}
}

func TestOwnedCommandInitialWaitAndEarlyCompletion(t *testing.T) {
	e, _ := testExecutor(t)
	if e.commandWait != 30*time.Second {
		t.Fatalf("initial execute_command wait = %s; want 30 seconds", e.commandWait)
	}
	e.BeginCommands(context.Background())
	defer e.StopCommands()
	result := commandTool(t, e, "execute_command", map[string]any{"command": "printf finished"})
	if result.Failed || result.Process == nil || result.Process.Status != "exited" || result.Process.ExitCode != 0 {
		t.Fatalf("fast command did not finish before the initial wait: %+v", result)
	}
}

func TestOwnedCommandRunningResultExplainsManagementTools(t *testing.T) {
	e, _ := testExecutor(t)
	e.commandWait = time.Millisecond
	e.BeginCommands(context.Background())
	defer e.StopCommands()
	started := commandTool(t, e, "execute_command", map[string]any{"command": "sleep 60"})
	if started.Process == nil || !toolapi.CommandActive(started.Process.Status) {
		t.Fatalf("command did not remain running: %+v", started)
	}
	id := started.Process.CommandID
	for _, result := range []toolapi.Result{started, commandTool(t, e, "wait_command", map[string]any{"command_id": id, "wait_seconds": 0})} {
		var body struct {
			CommandID string `json:"command_id"`
			Status    string
			Next      string `json:"next"`
		}
		if err := json.Unmarshal(result.Content, &body); err != nil {
			t.Fatal(err)
		}
		if result.Failed || body.CommandID != id || !toolapi.CommandActive(body.Status) {
			t.Fatalf("running observation changed command lifetime: %s", result.Content)
		}
		for _, name := range []string{"tools.command(", "wait", "stop", "list", "keep"} {
			if !strings.Contains(body.Next, name) {
				t.Fatalf("actual model response lacks %s guidance: %s", name, result.Content)
			}
		}
	}
}
