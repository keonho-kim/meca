// Purpose: Decode an immutable snapshot once for a bounded display or model rendition.
// Pattern: Cancellable codec boundary.
// Usage: Render supplies UI previews. ForModel prepares an independent model image.
// Related: internal/media/thumbnail/model.go, internal/processmemory/transient.go.
package thumbnail

import (
	"bytes"
	"context"
	"image"
	"image/png"

	"github.com/keonho-kim/meca/internal/agent/media"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/media/imagefile"
	"github.com/keonho-kim/meca/internal/processmemory"
	"golang.org/x/image/draw"
)

// Edge is the maximum display-preview dimension advertised by capabilities.
const Edge = 256

func Render(ctx context.Context, value media.Image) ([]byte, error) {
	var output bytes.Buffer
	err := withPixels(ctx, value.Data, 2<<20, func(source image.Image, orientation int) error {
		size := fit(source.Bounds().Size(), Edge)
		result := image.NewNRGBA(image.Rectangle{Max: size})
		draw.ApproxBiLinear.Scale(result, result.Bounds(), source, source.Bounds(), draw.Src, nil)
		encoder := png.Encoder{CompressionLevel: png.BestSpeed}
		return encoder.Encode(&output, orientPreview(result, orientation))
	})
	if err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func fit(size image.Point, edge int) image.Point {
	long := max(size.X, size.Y)
	if long <= edge {
		return size
	}
	return image.Pt(max(1, size.X*edge/long), max(1, size.Y*edge/long))
}

func withPixels(ctx context.Context, data []byte, extra int64, render func(image.Image, int) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return err
	}
	pixels := int64(config.Width) * int64(config.Height)
	if config.Width < 1 || config.Height < 1 || config.Width > media.MaxPixels || config.Height > media.MaxPixels || pixels > media.MaxPixels {
		return fault.Errorf(diag.MediaImageExceedsThePixelDecodeBudget, media.MaxPixels)
	}
	release, err := processmemory.AcquireDecode(ctx, pixels*8+int64(len(data))*2+extra)
	if err != nil {
		return err
	}
	defer release()
	input := data
	if format == "webp" && len(input) > 20 && string(input[12:16]) == "VP8X" && input[20]&2 != 0 {
		input, err = imagefile.FirstWebPFrame(input, config.Width, config.Height)
		if err != nil {
			return err
		}
	}
	source, _, err := image.Decode(bytes.NewReader(input))
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := render(source, displayOrientation(data)); err != nil {
		return err
	}
	return ctx.Err()
}
