// Purpose: Select WSL or native clipboard input and map dependency errors to central diagnostics.
// Pattern: Concrete input adapter composition.
// Usage: ReadImage keeps clipboard access behind explicit TUI paste actions.
// Related: internal/tui/clipboard/worker.go, internal/tui/clipboard/wsl.go.
package clipboard

import (
	"context"
	"errors"
	"runtime"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func readLocalImage(ctx context.Context) ([]byte, error) {
	var value imageSnapshot
	var err error
	switch {
	case runtime.GOOS == "darwin":
		value, err = readNativeWorker(ctx)
	default:
		value, err = nativeSelection(ctx)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, clipboardError(err)
	}
	if value.FileURL != "" {
		return snapshotFile(ctx, localFilePath(value.FileURL))
	}
	return value.Data, nil
}

func clipboardError(err error) error {
	var failure *faults.Error
	if errors.As(err, &failure) {
		return err
	}
	if errors.Is(err, errNoData) {
		return faults.New(diag.InvalidArgument, diag.ClipboardImageUnavailable)
	}
	if errors.Is(err, errImageLimit) {
		return faults.New(diag.InvalidArgument, diag.ClipboardImageTooLarge)
	}
	if errors.Is(err, errUnavailable) || errors.Is(err, errUnsupported) {
		return faults.New(diag.Unavailable, diag.ClipboardImageNativeUnavailable)
	}
	return faults.New(diag.Unavailable, diag.ClipboardImageReadFailed)
}
