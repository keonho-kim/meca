// Purpose: Capture user-selected images as immutable input snapshots.
// Pattern: Explicit filesystem adapter. Literal prompt text is never decoded.
// Usage: One-shot clients resolve image flags inside the selected project.
// Related: internal/commands/input/request.go, internal/media/imagefile/decode.go.
package input

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/keonho-kim/meca/internal/agent/media"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/media/imagefile"
)

func FromFiles(ctx context.Context, project, text string, paths []string) (Request, error) {
	r := Capture(text, nil)
	if len(paths) == 0 {
		return r, nil
	}
	if len(paths) > media.MaxImages {
		return Request{}, fault.New(diag.InvalidArgument, diag.MediaImageCollectionLimit)
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		return Request{}, err
	}
	defer root.Close()
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return Request{}, err
		}
		info, e := root.Stat(path)
		if e != nil {
			return Request{}, e
		}
		if !info.Mode().IsRegular() || info.Size() > media.MaxBytes {
			return Request{}, fault.Errorf(diag.ServerImageMissing)
		}
		f, opened, e := filemeta.Inspect(root.OpenFile(path, os.O_RDONLY|filemeta.Nonblock, 0))
		if e != nil {
			return Request{}, e
		}
		// The selected name can change between discovery and open. Read only
		// the same regular file and never block opening a replacement pipe.
		if !opened.Mode().IsRegular() || !os.SameFile(info, opened) || opened.Size() > media.MaxBytes {
			return Request{}, errors.Join(fault.Errorf(diag.ServerImageMissing), f.Close())
		}
		data, e := io.ReadAll(io.LimitReader(f, media.MaxBytes+1))
		if e = errors.Join(e, f.Close()); e != nil {
			return Request{}, e
		}
		image, e := imagefile.Decode(ctx, path, data)
		if e != nil {
			return Request{}, e
		}
		r.Images = append(r.Images, image)
		if e = media.CheckInput(r.Images); e != nil {
			return Request{}, e
		}
	}
	return r, nil
}
