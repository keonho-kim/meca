// Purpose: Resolve project application paths and bind desktop operations to the local executor.
// Pattern: Prepared command adapter with a final path recheck.
// Usage: A worker uses its own session regardless of agent mode.
// Related: internal/tools/local/prepare.go, internal/tools/desktop/session.go.
package local

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/desktop"
)

type desktopOperation struct {
	operation
	path string
}

func (op *desktopOperation) executable() (string, error) {
	target, err := op.executor.resolve(policy.Directory, op.input.Path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(target.absolute)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" && info.IsDir() && strings.HasSuffix(target.absolute, ".app") {
		return target.absolute, nil
	}
	if !filemeta.Executable(info) || runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(target.absolute), ".exe") {
		return "", fault.Errorf(diag.DesktopPath)
	}
	return target.absolute, nil
}
func (op *desktopOperation) Execute(ctx context.Context) (tool.Result, error) {
	if err := op.claim(ctx); err != nil {
		return tool.Result{}, err
	}
	in := op.input
	data, err := op.executor.desktop.Run(ctx, desktop.Request{Action: in.Action, Path: op.path, Recheck: op.executable, Target: in.Target, Value: in.Value, Direction: in.Direction})
	if err != nil {
		return tool.Result{}, err
	}
	body, err := json.Marshal(data)
	return tool.Result{Summary: op.spec.Label, Content: body}, err
}
