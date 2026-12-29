//go:build !windows

// Purpose: Read images from the native macOS or Linux clipboard.
// Pattern: Build-selected platform adapter.
// Usage: The public paste path guards remote terminals before selecting a backend.
// Related: internal/tui/clipboard/reader.go.
package clipboard

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/media"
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
	return native.ReadImage(ctx, media.MaxBytes)
}
