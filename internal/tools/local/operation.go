// Purpose: Bind target metadata and one-shot admission shared by concrete prepared tool operations.
// Pattern: One-shot operation lifecycle.
// Usage: Each prepared action runs behind the same ownership and scope check.
// Related: internal/tools/local/prepare.go, internal/tools/local/textedit/patch.go.
package local

import (
	"context"
	"sync/atomic"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	toolcatalog "github.com/keonho-kim/meca/internal/tools/local/catalog"
)

// Only the execution boundary is exported to the runner. Concrete actions
// implement the effect and the checks specific to its target.
type localAction interface {
	base() *operation
	execute(context.Context) (toolapi.Result, error)
}

type operation struct {
	action      localAction
	release     func()
	executor    *Executor
	scope       policy.Scope
	spec        toolcatalog.Specification
	input       toolcatalog.Arguments
	preparation toolapi.Preparation
	executed    atomic.Bool
}

func (op *operation) Preparation() toolapi.Preparation { return op.preparation }

func (op *operation) base() *operation { return op }

// Release competes with Execute for ownership. A rejected duplicate can never
// return a live writer's workspace reservation while that writer is running.
func (op *operation) Release() {
	if op.release != nil && op.executed.CompareAndSwap(false, true) {
		op.release()
	}
}

func (op *operation) Execute(ctx context.Context) (toolapi.Result, error) {
	if err := ctx.Err(); err != nil {
		op.Release()
		return toolapi.Result{}, err
	}
	if err := op.scope.Check(); err != nil {
		op.Release()
		return toolapi.Result{}, err
	}
	if !op.executed.CompareAndSwap(false, true) {
		return toolapi.Result{}, faults.Errorf(diagcatalog.LocalPreparedOperationHasAlreadyExecuted)
	}
	if op.release != nil {
		defer op.release()
	}
	return op.action.execute(ctx)
}

func (op *operation) mutable() error {
	if op.executor.ActiveCommand() != "" {
		return faults.Errorf(diagcatalog.LocalCommandsAreStillRunningWaitCommandOr)
	}
	return nil
}

func (op *operation) currentTarget(original target) (target, error) {
	current, err := op.executor.resolve(op.scope, op.input.Path)
	if err != nil {
		return target{}, err
	}
	if current.absolute != original.absolute {
		return target{}, &faults.Failure{Code: diagcatalog.StaleTarget, Detail: diagcatalog.Text(diagcatalog.LocalTargetChangedAfterPreparation), Next: diagcatalog.Text(diagcatalog.LocalInspectTheIntendedPathAndItsCurrent)}
	}
	return current, nil
}
