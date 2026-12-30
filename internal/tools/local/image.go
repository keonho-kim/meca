// Purpose: Read a stable policy-checked raster snapshot without recording a filesystem mutation.
// Pattern: Read-only filesystem adapter with one decoder at a time per executor.
// Usage: Prepared view_image operations revalidate their source before reading it.
// Related: internal/tools/local/image_read.go, internal/tools/vision/image.go, internal/tools/local/paths.go.
package local

import (
	"context"
	"errors"
	"os"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/tools/vision"
)

type imageOperation struct {
	operation
	source target
}

func (op *imageOperation) execute(ctx context.Context) (out toolapi.Result, err error) {
	if _, err := op.currentTarget(op.source); err != nil {
		return out, err
	}
	select {
	case op.executor.imageReads <- struct{}{}:
		defer func() { <-op.executor.imageReads }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	info, err := op.source.root.Stat(op.source.relative)
	if err != nil {
		return out, err
	}
	if !info.Mode().IsRegular() {
		return out, faults.Errorf(diagcatalog.LocalImageMustBeARegularFile)
	}
	file, before, err := filemeta.Inspect(filemeta.OpenLeaf(op.source.root, op.source.relative, os.O_RDONLY, 0))
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if !before.Mode().IsRegular() {
		return out, faults.Errorf(diagcatalog.LocalImageMustBeARegularFile)
	}
	data, err := readImageBytes(ctx, file, before.Size())
	if err != nil {
		return out, err
	}
	current, err := op.executor.resolve(op.scope, op.input.Path)
	if err != nil {
		return out, err
	}
	after, err := current.root.Stat(current.relative)
	if err != nil {
		return out, err
	}
	if current.absolute != op.source.absolute || !filemeta.SameSnapshot(before, after) {
		return out, &faults.Failure{Code: diagcatalog.StaleTarget, Detail: diagcatalog.Text(diagcatalog.LocalImageChangedWhileReadingItsSnapshot), Next: diagcatalog.Text(diagcatalog.LocalViewTheIntendedImageAgain)}
	}
	return vision.Snapshot(ctx, op.source.absolute, op.executor.redact(op.source.absolute), data)
}
