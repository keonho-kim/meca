// Purpose: Prepare a host command and expose detected output targets for Team coordination.
// Pattern: One-shot prepared process operation with optional workspace admission.
// Usage: Executor.Prepare freezes command text and environment; the process registry owns execution.
// Related: internal/tools/local/command.go, internal/tools/local/redirects.go, internal/tools/team/command_admission.go.
package local

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/tools/searchbin"
)

type commandOperation struct {
	operation
	environment []string
	search      bool
	admit       func(context.Context) (func(), error)
}

func (op *commandOperation) Execute(ctx context.Context) (toolapi.Result, error) {
	if err := op.claim(ctx); err != nil {
		return toolapi.Result{}, err
	}
	if strings.Contains(op.input.Command, "MECA_SCRATCH") || strings.Contains(op.input.Stdin, "MECA_SCRATCH") {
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
	op.environment, op.search = env, search
	return op.command(ctx)
}
func (op *commandOperation) admitCommand(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if op.admit != nil {
		return op.admit(ctx)
	}
	return nil, nil
}
func (op *commandOperation) prepareCommand() {
	op.preparation.Target = op.input.Command
	if op.admit != nil {
		if paths, ok := op.executor.literalOutputs(op.input.Command, true); ok {
			op.preparation.Paths = paths
		}
	}
	op.environment = slices.DeleteFunc(os.Environ(), func(item string) bool {
		name, _, _ := strings.Cut(item, "=")
		return name == "MECA_SCRATCH" || connection.IsProviderKey(name)
	})
}
