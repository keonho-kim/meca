// Purpose: Resolve drive paths and read the host clipboard from a local WSL session.
// Pattern: Request-scoped WSL adapters.
// Usage: Pasted paths use wslpath. Clipboard images use the existing binary bridge.
// Related: internal/host/wsl/discovery.go, internal/tui/clipboard/process.go.
package clipboard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	native "golang.design/x/clipboard"

	"github.com/keonho-kim/meca/internal/agent/media"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host/wsl"
)

// Let WSL resolve the distribution's actual drive mounts. Never interpolate a
// filename into a shell command or assume that the mount root is /mnt.
func wslImagePath(ctx context.Context, path string) (string, error) {
	cmd := exec.CommandContext(ctx, "wslpath", "-a", "-u", strings.ReplaceAll(path, "/", "\\"))
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	local := strings.TrimSuffix(string(out), "\n")
	if len(local) > 4096 || strings.ContainsAny(local, "\r\n\x00") || strings.HasPrefix(local, "//") {
		return "", os.ErrInvalid
	}
	return local, nil
}

// The Windows Job Object bounds conversion memory in that process.
// readProcess reserves only the framed bytes received by MECA.
func readWSL(ctx context.Context) (native.Image, error) {
	path, err := wsl.PowerShell()
	if err != nil {
		return native.Image{}, faults.New(diag.Unavailable, diag.ClipboardImageWSLUnavailable)
	}
	script := fmt.Sprintf(windowsImageScriptTemplate,
		media.MaxBytes, media.MaxPixels, workerEmpty, workerLimit, workerFailed,
		windowsResourceTypes, int64(media.MaxPixels)*8+int64(media.MaxBytes)*2,
	)
	cmd := exec.CommandContext(ctx, path, "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	value, err := readProcess(ctx, cmd)
	var failure *faults.Error
	if errors.As(err, &failure) {
		return value, err
	}
	if err != nil && !errors.Is(err, native.ErrNoData) && !errors.Is(err, native.ErrImageLimit) && ctx.Err() == nil {
		return value, faults.New(diag.Unavailable, diag.ClipboardImageWSLUnavailable)
	}
	return value, err
}
