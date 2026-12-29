// Purpose: Own frozen recursive directory targets and guard their creation lifecycle.
// Pattern: Concrete prepared directory execution.
// Usage: Executor.Prepare creates this operation for create_directory.
// Related: internal/tools/local/directories.go, internal/tools/local/directory_execution.go.
package local

import (
	"context"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

type directoryOperation struct {
	operation
	directories []directoryTarget
}

func (op *directoryOperation) Execute(ctx context.Context) (toolapi.Result, error) {
	if err := op.claimMutation(ctx); err != nil {
		return toolapi.Result{}, err
	}
	return op.createDirectories(ctx)
}
