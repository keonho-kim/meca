// Purpose: Validate local folder selections and keep remote sessions out of native dialogs.
// Pattern: Desktop I/O adapter with caller-owned cancellation.
// Usage: The full binary injects Pick into the UI transport; TUI and the engine do not import it.
// Related: internal/desktop/folderpicker/picker_darwin.go, internal/desktop/folderpicker/picker_linux.go.
package folderpicker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/platform"
)

func Pick(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_CLIENT") != "" {
		return "", fault.New(diag.Unavailable, diag.FolderPickerUnavailable)
	}
	path, err := pick(ctx)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		if fault.Code(err) == diag.Unavailable {
			return "", err
		}
		return "", fault.New(diag.Internal, diag.FolderPickerFailureCause, err)
	}
	return SelectedFolder(path)
}

// SelectedFolder validates paths from both WebUI pickers and native windows.
func SelectedFolder(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	if !platform.ValidWorkspacePath(path) || len(path) > 4096 || !utf8.ValidString(path) || strings.ContainsRune(path, 0) || !filepath.IsAbs(path) {
		return "", fault.New(diag.Internal, diag.FolderPickerFailed)
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return "", fault.New(diag.Internal, diag.FolderPickerFailed)
	}
	return path, nil
}
