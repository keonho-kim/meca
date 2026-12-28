// Purpose: Exercise the model image budget, original ownership and fine detail preservation.
// Pattern: Functional raster tests with deterministic inputs.
// Usage: go test ./internal/media/thumbnail.
// Related: internal/media/thumbnail/model.go, internal/media/thumbnail/scale.go.
package thumbnail

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/media"
)

func TestVisionPreservesThinLinesAndAlpha(t *testing.T) {
	// Three source columns overlap two output pixels. Transparent blue
	// contributes no color and the central single-pixel line reaches both.
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{B: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 255, A: 255})
	src.SetNRGBA(2, 0, color.NRGBA{B: 255})
	got, err := scale(t.Context(), src, image.Pt(2, 1), 1)
	if err != nil {
		t.Fatal(err)
	}
	for x := range 2 {
		if p := color.NRGBAModel.Convert(got.At(x, 0)); p != (color.NRGBA{R: 255, A: 85}) {
			t.Fatalf("line or transparency lost at %d: %v", x, p)
		}
	}
}

func TestVisionKeepsSmallOriginalAndFitsLargePixels(t *testing.T) {
	for _, size := range []image.Point{{1920, 1080}, {512, 4096}, {1800, 1800}, {1, 8193}} {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewGray(image.Rectangle{Max: size})); err != nil {
			t.Fatal(err)
		}
		src, err := media.New("screen.png", "image/png", "png", size.X, size.Y, b.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		original := bytes.Clone(src.Data)
		got, err := ForModel(t.Context(), src)
		if err != nil {
			t.Fatal(err)
		}
		switch size {
		case image.Pt(1920, 1080), image.Pt(512, 4096):
			if !bytes.Equal(got.Data, original) || got.Digest != src.Digest {
				t.Fatal("in-budget image changed")
			}
		default:
			if got.Width > maxEdge || got.Height > maxEdge || (got.Width+31)/32*((got.Height+31)/32) > maxPatches {
				t.Fatalf("oversized model view: %dx%d", got.Width, got.Height)
			}
		}
		if !bytes.Equal(src.Data, original) {
			t.Fatal("source changed")
		}
	}
}

func TestVisionFitsNoisyImageWithoutLossyCodec(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	rng := rand.NewChaCha8([32]byte{})
	if _, err := rng.Read(src.Pix); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	if err := encoder.Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	original, err := media.New("noise.png", "image/png", "png", 1024, 1024, b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	result, err := ForModel(t.Context(), original)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(result.Data))
	if err != nil || decoded.Bounds().Dx() != result.Width || result.Width != result.Height || len(result.Data) > maxModelBytes {
		t.Fatalf("invalid PNG or exceeded byte budget: %d %v", len(result.Data), err)
	}
}
