// Purpose: Apply shared-workspace admission around real local effects with declared target ownership.
// Pattern: Prepared operation decorator.
// Usage: Files reserve before preparation; commands reserve known targets only at execution.
// Related: internal/tools/team/executor.go, internal/tools/team/workspace/workspace.go.
package team

import (
	"context"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/team/workspace"
)

type localOperation struct {
	executor  *Executor
	call      toolapi.Call
	operation toolapi.Execution
	held      *workspace.Lease
	writing   bool
	paths     []string
}

func (op *localOperation) Preparation() toolapi.Preparation { return op.operation.Preparation() }
func (op *localOperation) Release() {
	if op.writing {
		op.writing = false
		op.executor.Peer.EndWrite(op.paths[0])
	}
	op.held.Release()
	op.held = nil
	toolapi.Release(op.operation)
}
func (op *localOperation) Execute(ctx context.Context) (toolapi.Result, error) {
	// The dispatcher releases the lease after recording the effect. A racing
	// writer must see either the reservation or the committed change.
	if !op.writing {
		defer op.Release()
	}
	e := op.executor
	switch op.call.Name {
	case "read_file":
		out, err := op.operation.Execute(ctx)
		if err == nil {
			err = e.annotateRead(&out)
		}
		return out, err
	case "list_directory", "wait_command", "keep_command", "cancel_command", "list_command_runs", "search_skills", "load_skill", "view_image", "read_skill_file":
		return op.operation.Execute(ctx)
	}

	if err := e.Peer.CheckUserDecision(); err != nil {
		return toolapi.Result{Failed: true, Failure: faults.FailureOf(err)}, err
	}
	if autoFile(op.call.Name) && !op.writing {
		return op.operation.Execute(ctx)
	}
	if err := e.checkWork(op.call.Name, op.paths); err != nil {
		failure := &faults.Failure{Code: diagcatalog.StaleTarget, Detail: err.Error(), Next: diagcatalog.Text(diagcatalog.TeamReadCurrentTeammateWorkAndRegenerateThis)}
		return toolapi.Result{Failed: true, Failure: failure}, failure
	}
	result, err := op.operation.Execute(ctx)
	if op.call.Name == "execute_command" && result.Process != nil && len(op.paths) > 0 {
		e.trackCommandPaths(result.Process.CommandID, op.paths)
	}

	return result, err
}
