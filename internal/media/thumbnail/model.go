// Purpose: Keep original attachment data in the journal and bound the visual input sent to models.
// Pattern: Stateless, aspect-preserving image projection.
// Usage: Provider message conversion calls ForModel only on a source cache miss.
// Related: internal/media/thumbnail/render.go, internal/provider/protocol/images.go.
package thumbnail

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"math"

	"github.com/keonho-kim/meca/internal/agent/media"
)

// A full HD screen fits. The area bound leaves room for long screenshots.
// The byte target keeps base64 within 5 MiB independently of the patch budget.
const (
	patchSide     = 32
	maxPatches    = 2048
	maxEdge       = 4096
	maxModelBytes = (5 << 20) / 4 * 3
)

func modelSize(size image.Point) image.Point {
	patches := func(v int) int { return (v + patchSide - 1) / patchSide }
	lo, hi := 1, min(maxEdge, max(size.X, size.Y))
	if max(size.X, size.Y) <= maxEdge && patches(size.X)*patches(size.Y) <= maxPatches {
		return size
	}
	// Find the largest edge that fits, including partial patches on both axes.
	for lo < hi {
		mid := (lo + hi + 1) / 2
		p := fit(size, mid)
		if patches(p.X)*patches(p.Y) <= maxPatches {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return fit(size, lo)
}

// ForModel returns an unchanged snapshot when it fits. Re-encoding never
// modifies the source or introduces a second lossy codec pass.
func ForModel(ctx context.Context, src media.Image) (media.Image, error) {
	if err := ctx.Err(); err != nil {
		return media.Image{}, err
	}
	if err := src.Check(); err != nil {
		return media.Image{}, err
	}
	size := image.Pt(src.Width, src.Height)
	if len(src.Data) <= maxModelBytes && modelSize(size) == size && displayOrientation(src.Data) == 1 {
		return src, nil
	}

	var result media.Image
	// Account for the destination, a possible rotation, encoder scratch
	// and a growable PNG buffer. No decoded pixels leave this reservation.
	const working = maxPatches * patchSide * patchSide * 20
	err := withPixels(ctx, src.Data, working, func(source image.Image, orientation int) error {
		original := source.Bounds().Size()
		target := modelSize(original)
		var buf bytes.Buffer
		for {
			frame, err := scale(ctx, source, target, orientation)
			if err != nil {
				return err
			}
			buf.Reset()
			if err = png.Encode(&buf, frame); err != nil {
				return err
			}
			if buf.Len() <= maxModelBytes {
				size := frame.Bounds().Size()
				result, err = media.New(src.Path, "image/png", "png", size.X, size.Y, buf.Bytes())
				return err
			}
			// High-entropy pixels may exceed the byte target. Always resample
			// from the decoded original, never a previously reduced image.
			ratio := math.Sqrt(float64(maxModelBytes) / float64(buf.Len()))
			edge := int(float64(max(target.X, target.Y)) * ratio * 0.95)
			target = fit(original, max(1, edge))
		}
	})
	return result, err
}
