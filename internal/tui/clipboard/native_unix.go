//go:build !windows

// Purpose: Read the native desktop selection or delegate to the WSL host.
// Pattern: Build-selected platform adapter.
// Usage: The public paste path guards remote terminals before selecting a backend.
// Related: internal/tui/clipboard/reader.go.
package clipboard

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/agent/media"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host/wsl"
	native "golang.design/x/clipboard"
)

type imageSnapshot = native.Image

var (
	errNoData      = native.ErrNoData
	errImageLimit  = native.ErrImageLimit
	errUnavailable = native.ErrUnavailable
	errUnsupported = native.ErrUnsupported
)

func nativeSelection(ctx context.Context) (imageSnapshot, error) {
	if !wsl.Available() {
		return native.ReadImage(ctx, media.MaxBytes)
	}
	path, err := wsl.PowerShell()
	if err == nil {
		value, err := readWindowsImage(ctx, path)
		var failure *faults.Error
		if err == nil || errors.As(err, &failure) || errors.Is(err, errNoData) || errors.Is(err, errImageLimit) || ctx.Err() != nil {
			return value, err
		}
	}
	return imageSnapshot{}, faults.New(diag.Unavailable, diag.ClipboardImageWSLUnavailable)
}

// Let WSL resolve the distribution's actual drive mounts. Never interpolate a
// filename into a shell command or assume that the mount root is /mnt.
func nativeDrivePath(ctx context.Context, path string) (string, error) {
	if !wsl.Available() {
		return "", os.ErrInvalid
	}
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
