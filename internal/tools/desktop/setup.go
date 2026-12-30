// Purpose: Inspect the native helper and guide the current macOS launcher through authorization.
// Pattern: Explicit, read-only permission probe with a separate user-initiated guide.
// Usage: Settings and runtime admission use the same Accessibility check.
// Related: internal/tools/desktop/session.go, internal/tools/desktop/cli.go.
package desktop

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/desktop/bundle"
	"github.com/keonho-kim/meca/internal/tools/desktop/vm"
)

func (e *environment) permissions(ctx context.Context, guide bool) (bool, bool, error) {
	var data struct {
		Accessibility struct{ State string }
		Recording     struct{ State string } `json:"screen_recording"`
	}
	args := []string{"permissions"}
	if guide {
		args = append(args, "--guide")
	}
	err := e.invoke(ctx, e.command(ctx, args...), "permissions", &data)
	return data.Accessibility.State == "granted", data.Recording.State == "granted", err
}

// CheckAccess never launches an application or provisions a display.
func CheckAccess(ctx context.Context, state string, guide bool) (bool, bool, error) {
	mode := vm.Mode(state)
	if mode == "off" || !bundle.Available(state) {
		return false, false, fault.Errorf(diag.DesktopHelperMissing)
	}
	if err := bundle.Verify(filepath.Dir(bundle.Path(state))); err != nil {
		return false, false, err
	}
	if runtime.GOOS != "darwin" || strings.HasPrefix(mode, "macos:") {
		if guide {
			return false, false, fault.Errorf(diag.DesktopUnsupported)
		}
		return true, true, nil
	}
	dir, err := os.MkdirTemp("", "meca-permissions-")
	if err != nil {
		return false, false, err
	}
	defer os.RemoveAll(dir)
	env := environment{dir: dir, mode: "project", helper: bundle.Path(state)}
	if err := env.init(ctx); err != nil {
		return false, false, err
	}
	return env.permissions(ctx, guide)
}
