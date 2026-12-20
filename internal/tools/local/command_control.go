// Purpose: Execute native list, wait and cancel controls for executor-owned commands.
// Pattern: Concrete prepared command-control adapter.
// Usage: Executor.Prepare returns these controls without reinterpreting them as shell commands.
// Related: internal/tools/local/commands.go, internal/tools/local/process/registry.go.
package local

import (
	"context"
	"fmt"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/local/process"
	resultfmt "github.com/keonho-kim/meca/internal/tools/result"
)

type commandControlOperation struct{ operation }

func (op *commandControlOperation) Execute(ctx context.Context) (toolapi.Result, error) {
	if err := op.claim(ctx); err != nil {
		return toolapi.Result{}, err
	}
	return op.commandControl(ctx)
}

func (op *commandControlOperation) commandControl(ctx context.Context) (toolapi.Result, error) {
	e := op.executor
	if op.spec.Name == "list_command_runs" {
		runs := e.CommandActivity()
		for _, item := range e.commands.Services.List() {
			runs = append(runs, toolapi.CommandRun{ID: item.ID, Command: e.redact(item.Command), Kept: true, Status: item.Status, ElapsedMillis: item.ElapsedMillis})
		}
		if runs == nil {
			runs = []toolapi.CommandRun{}
		}
		return resultfmt.Encode(map[string]any{"runs": runs}, fmt.Sprintf("%d owned command runs", len(runs)))
	}
	id := op.input.CommandID
	if op.spec.Name == "keep_command" {
		state, err := e.commands.Wait(ctx, id, 0)
		if err != nil {
			return toolapi.Result{}, err
		}
		if err = e.commands.Keep(ctx, id, e.commandLabel(id, state.Command)); err != nil {
			return toolapi.Result{}, err
		}
		e.liveOutputs.forget(id)
		return resultfmt.Encode(map[string]any{"status": "running", "command_id": id, "kept": true}, "Kept command "+id)
	}
	duration := op.observationWindow(process.DefaultWait)
	if kept, found, err := e.commands.Services.Control(ctx, id, op.spec.Name == "cancel_command", duration); found {
		if err != nil {
			return toolapi.Result{}, err
		}
		return keptResult(kept)
	}
	var state process.State
	var err error
	if op.spec.Name == "cancel_command" {
		state, err = e.commands.Cancel(ctx, op.input.CommandID)
	} else {
		state, err = e.commands.Wait(ctx, op.input.CommandID, duration)
	}
	if err != nil {
		// Collected commands are no longer active; their executor-owned archive
		// still supports repeated inspection without signaling an OS PID.
		if result, readErr := e.readCommandResult(op.input.CommandID); readErr == nil {
			if op.spec.Name == "cancel_command" {
				result.Failed = false
				result.Failure = nil
			}
			return result, nil
		}
		return toolapi.Result{}, err
	}
	result, err := e.commandResult(state)
	if op.spec.Name == "cancel_command" && state.Error == "" {
		err = nil
	}
	if op.spec.Name == "cancel_command" && err == nil {
		result.Failed = false
		result.Failure = nil
	}
	return result, err
}

// Kept processes stop capturing output at handoff. Preserve the normal command
// result contract without attaching a second terminal event to the original run.
func keptResult(state process.State) (toolapi.Result, error) {
	summary := "Session process " + state.ID + " " + state.Status
	if state.Status == "running" {
		return resultfmt.Encode(pendingResult{CommandID: state.ID, Status: state.Status, ElapsedMillis: state.ElapsedMillis, Next: "Kept until session close. Use the stop action to end it."}, summary)
	}
	return resultfmt.Encode(process.Output{CommandID: state.ID, Started: true, Status: state.Status, ExitCode: state.ExitCode}, summary)
}
