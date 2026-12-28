// Purpose: Average source pixels by coverage so fine lines survive large reductions.
// Pattern: Streaming box filter with a single accumulator row.
// Usage: ForModel passes a target no larger than the source.
// Related: internal/media/thumbnail/model.go, internal/media/thumbnail/orientation.go.
package thumbnail

import (
	"context"
	"image"
	"image/draw"
)

func scale(ctx context.Context, source image.Image, size image.Point, orientation int) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bounds := source.Bounds()
	if size == bounds.Size() && orientation == 1 {
		return source, nil
	}
	dst := image.NewNRGBA(image.Rectangle{Max: size})
	w, h := bounds.Dx(), bounds.Dy()
	// Read premultiplied RGBA in bounded strips even for very wide rasters.
	strip := image.NewRGBA(image.Rect(0, 0, min(w, 8192), 1))
	row := make([][4]uint64, size.X)
	area := uint64(w * h)
	left, dy := h, 0
	for y := 0; y < h; y++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for rem := size.Y; rem > 0; {
			weight := min(left, rem)
			accumulate(source, strip, bounds.Min.Y+y, row, weight)
			left -= weight
			rem -= weight
			if left != 0 {
				continue
			}
			line := dst.Pix[dy*dst.Stride:]
			for x, p := range row {
				a := p[3]
				if a == 0 {
					continue
				}
				for k := range 3 {
					line[x*4+k] = byte((p[k]*255 + a/2) / a)
				}
				line[x*4+3] = byte((a + area/2) / area)
			}
			clear(row)
			left = h
			dy++
		}
	}
	return orientPreview(dst, orientation), ctx.Err()
}

// Measure horizontal spans in units of 1/destination width. A source
// pixel can straddle a boundary. The two contributions sum to its full area.
func accumulate(src image.Image, strip *image.RGBA, y int, row [][4]uint64, weight int) {
	b := src.Bounds()
	left, dx := b.Dx(), 0
	for x := b.Min.X; x < b.Max.X; x += strip.Rect.Dx() {
		n := min(strip.Rect.Dx(), b.Max.X-x)
		draw.Draw(strip, image.Rect(0, 0, n, 1), src, image.Pt(x, y), draw.Src)
		for i := 0; i < n*4; i += 4 {
			p := strip.Pix[i : i+4]
			for rem := len(row); rem > 0; {
				span := min(rem, left)
				factor := uint64(weight * span)
				sum := &row[dx]
				sum[0] += uint64(p[0]) * factor
				sum[1] += uint64(p[1]) * factor
				sum[2] += uint64(p[2]) * factor
				sum[3] += uint64(p[3]) * factor
				left -= span
				rem -= span
				if left == 0 {
					left = b.Dx()
					dx++
				}
			}
		}
	}
}
