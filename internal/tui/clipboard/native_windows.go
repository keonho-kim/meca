// Purpose: Use the same bounded Windows Forms image reader locally and from WSL.
// Pattern: Build-selected platform adapter.
// Usage: Desktop clipboard conversion is isolated from the terminal event loop.
// Related: internal/tui/clipboard/wsl_script.go.
package clipboard

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/platform"
)

type imageSnapshot struct {
	Data    []byte
	FileURL string
}

var (
	errNoData      = io.EOF
	errImageLimit  = io.ErrShortBuffer
	errUnavailable = os.ErrPermission
	errUnsupported = os.ErrInvalid
)

func nativeSelection(ctx context.Context) (imageSnapshot, error) {
	path, err := platform.WindowsPowerShell()
	if err != nil {
		return imageSnapshot{}, errUnavailable
	}
	return readWindowsImage(ctx, path)
}

func nativeDrivePath(_ context.Context, path string) (string, error) {
	return filepath.FromSlash(path), nil
}
