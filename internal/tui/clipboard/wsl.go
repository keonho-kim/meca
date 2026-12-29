//go:build !windows

// Purpose: Read images through Windows PowerShell locally and from WSL.
// Pattern: Bounded native image bridge.
// Usage: The native desktop and WSL share a binary framing contract.
// Related: internal/host/wsl/discovery.go, internal/tui/clipboard/process.go.
package clipboard

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/keonho-kim/meca/internal/agent/media"
)

// The Windows Job Object bounds conversion memory in that process.
// readProcess reserves only the framed bytes received by MECA.
func readWindowsImage(ctx context.Context, path string) (imageSnapshot, error) {
	script := fmt.Sprintf(windowsImageScriptTemplate,
		media.MaxBytes, media.MaxPixels, workerEmpty, workerLimit, workerFailed,
		windowsResourceTypes, int64(media.MaxPixels)*8+int64(media.MaxBytes)*2,
	)
	cmd := exec.CommandContext(ctx, path, "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	return readProcess(ctx, cmd)
}
