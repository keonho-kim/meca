// Purpose: Bind target metadata and one-shot admission shared by concrete prepared tool operations.
// Pattern: One-shot operation lifecycle.
// Usage: Concrete file, directory, command, control and image executions claim their own gate.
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

type operation struct {
	callID            string
	executionID       string
	parentExecutionID string
	batchID           string
	executor          *Executor
	scope             policy.Scope
	spec              toolcatalog.Specification
	input             toolcatalog.Arguments
	preparation       toolapi.Preparation
	executed          atomic.Bool
}

func (op *operation) Preparation() toolapi.Preparation { return op.preparation }

func (op *operation) claim(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := op.scope.Check(); err != nil {
		return err
	}
	if !op.executed.CompareAndSwap(false, true) {
		return faults.Errorf(diagcatalog.LocalPreparedOperationHasAlreadyExecuted)
	}
	return nil
}

// File and directory changes already hold the workspace reservation here.
// MCP checks mutable only after acquiring its deferred workspace reservation.
func (op *operation) claimMutation(ctx context.Context) error {
	if err := op.claim(ctx); err != nil {
		return err
	}
	return op.mutable()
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
