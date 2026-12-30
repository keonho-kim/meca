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

// An app can install the extension while this conversation is open. Probe
// only at tool discovery or use, with one session per executor once installed.
func (e *Executor) desktopSession() *desktop.Session {
	if current := e.desktop.Load(); current != nil || e.desktopState == "" {
		return current
	}
	s := desktop.New(e.desktopState, e.artifacts, e.redact, e.views)
	if s == nil || e.desktop.CompareAndSwap(nil, s) {
		return s
	}
	return e.desktop.Load()
}

type desktopOperation struct {
	operation
	path     string
	prepared os.FileInfo
	stamp    int64
}

func (op *desktopOperation) executable(ctx context.Context) (string, error) {
	target, err := op.executor.resolve(policy.Directory, op.input.Path)
	if err != nil {
		return "", err
	}
	// Validate the actual binary, including the program inside a macOS bundle.
	path, err := desktop.ExecutablePath(ctx, target.absolute)
	if err != nil {
		return "", err
	}
	info, stamp, err := filemeta.Pin(path)
	if err != nil {
		return "", err
	}
	if !filemeta.Executable(info) || runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe") {
		return "", fault.Errorf(diag.DesktopPath)
	}
	if old := op.prepared; old != nil {
		if !filemeta.SameSnapshot(old, info) || op.stamp != stamp {
			return "", fault.Errorf(diag.DesktopPath)
		}
	} else {
		op.prepared, op.stamp = info, stamp
	}
	return target.absolute, nil
}
func (op *desktopOperation) execute(ctx context.Context) (tool.Result, error) {
	in := op.input
	data, err := op.executor.desktop.Load().Run(ctx, desktop.Request{Action: in.Action, Path: op.path, Recheck: op.executable, Target: in.Target, Value: in.Value, Direction: in.Direction})
	if err != nil {
		return tool.Result{}, err
	}
	body, err := json.Marshal(data)
	return tool.Result{Summary: op.spec.Label, Content: body}, err
}
