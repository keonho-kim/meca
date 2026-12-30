// Purpose: Prepare a host command and expose detected output targets for Team coordination.
// Pattern: One-shot prepared process operation with optional workspace admission.
// Usage: Executor.Prepare freezes command text and environment; the process registry owns execution.
// Related: internal/tools/local/process/registry.go, internal/tools/local/redirects.go, internal/tools/team/command_admission.go.
package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/tools/local/process"
	"github.com/keonho-kim/meca/internal/tools/searchbin"
)

type commandOperation struct {
	operation
	environment []string
	identity    process.CallIdentity
	admit       func(context.Context) (func(), error)
}

func (op *commandOperation) execute(ctx context.Context) (toolapi.Result, error) {
	if runtime.GOOS == "windows" || strings.Contains(op.input.Command, "MECA_SCRATCH") || strings.Contains(op.input.Stdin, "MECA_SCRATCH") {
		dir := filepath.Join(op.executor.artifacts, "scratch")
		if err := os.MkdirAll(dir, 0700); err != nil {
			return toolapi.Result{}, err
		}
		op.environment = append(op.environment, "MECA_SCRATCH="+dir)
	}
	env, search, err := searchbin.Shell(ctx, op.executor.home, op.input.Command, op.input.Stdin, op.environment)
	if err != nil {
		return toolapi.Result{}, err
	}
	command := process.Command{Service: op.input.Service, Directory: op.executor.project, Text: op.input.Command, Stdin: op.input.Stdin, Env: env, Search: search}
	if n, ok := toolapi.OutputAllowance(ctx); ok {
		command.ViewBytes = min(n, maxProjectedText)
	}
	id, err := op.executor.commands.Start(ctx, command, op.identity, op.admit)
	if err != nil {
		if id != "" {
			state, waitErr := op.executor.commands.Wait(context.Background(), id, 0)
			result, readErr := op.executor.commandResult(state)
			return result, errors.Join(err, waitErr, readErr)
		}
		return toolapi.Result{}, err
	}
	duration := op.observationWindow(op.executor.commandWait)
	if op.input.Service {
		duration = 0
	}
	state, err := op.executor.commands.Wait(ctx, id, duration)
	if err != nil {
		state, cancelErr := op.executor.commands.Cancel(context.Background(), id)
		result, readErr := op.executor.commandResult(state)
		return result, errors.Join(err, cancelErr, readErr)
	}
	return op.executor.commandResult(state)
}

func (op *operation) observationWindow(fallback time.Duration) time.Duration {
	if op.input.WaitSeconds != nil {
		return time.Duration(*op.input.WaitSeconds) * time.Second
	}
	return fallback
}

func (op *commandOperation) prepareCommand(ctx context.Context, call toolapi.Call) error {
	op.identity = process.CallIdentity{CallID: call.ID, ExecutionID: call.ExecutionID, ParentExecutionID: call.ParentExecutionID, BatchID: call.BatchID}
	op.preparation.Target = op.input.Command
	if op.admit != nil {
		plans, err := op.executor.shellOutputs(ctx, []toolapi.Call{call}, true)
		if err != nil {
			return err
		}
		op.preparation.Paths = plans[0].Paths
		op.preparation.UnresolvedWrite = plans[0].Unknown
	}
	op.environment = slices.DeleteFunc(os.Environ(), func(item string) bool {
		name, _, _ := strings.Cut(item, "=")
		if runtime.GOOS == "windows" {
			name = strings.ToUpper(name)
		}
		return name == "MECA_SCRATCH" || connection.IsProviderKey(name)
	})
	return nil
}
