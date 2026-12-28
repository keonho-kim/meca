// Purpose: Identify image paths, empty paste events and encoded rasters in the composer.
// Pattern: Single pass over immutable slices followed by worker-owned decoding.
// Usage: Only the composer classifies attachments. Keep code and inline data literal.
// Related: internal/tui/session/image_paste.go, internal/media/imagefile/decode.go.
package session

import (
	"context"
	"encoding/base64"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/media"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/media/imagefile"
	"github.com/keonho-kim/meca/internal/tui/clipboard"
)

func decodeRasterPaste(ctx context.Context, parts []string) ([]media.Image, error) {
	if len(parts) > media.MaxImages {
		return nil, fault.New(diag.InvalidArgument, diag.MediaImageCollectionLimit)
	}
	images := make([]media.Image, 0, len(parts))
	for _, part := range parts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// Check the encoded upper bound before allocating a decoding buffer.
		// Count line separators only for a potentially oversized paragraph.
		limit := base64.StdEncoding.EncodedLen(media.MaxBytes)
		if len(part) > limit {
			if len(part)-strings.Count(part, "\n")-strings.Count(part, "\r") > limit {
				return nil, fault.New(diag.ResourceExhausted, diag.MediaImageExceedsTheByteLimitOrIs, media.MaxBytes)
			}
			part = strings.NewReplacer("\r", "", "\n", "").Replace(part)
		}
		data, err := base64.StdEncoding.Strict().DecodeString(part)
		if err != nil {
			return nil, fault.New(diag.InvalidArgument, diag.MediaImageDataInvalid)
		}
		img, err := imagefile.Decode(ctx, "clipboard", data)
		if err != nil {
			return nil, err
		}
		images = append(images, img)
		if err = media.CheckInput(images); err != nil {
			return nil, err
		}
	}
	return images, nil
}

func (a *app) attachTerminalPaste(text string) bool {
	draft := a.compose.editor.Before()
	if strings.Count(draft, "```")%2 != 0 || strings.Count(draft, "~~~")%2 != 0 {
		return false
	}
	if text == "" {
		if a.pasted.sawKey || !clipboard.LocalPaste() || a.imagePasteBusy {
			return false
		}
		a.pasteImage(true)
		return true
	}
	if path := clipboard.PastedImagePath(text); path != "" && clipboard.LocalPaste() && !a.imagePasteBusy {
		a.readImages(func(ctx context.Context) ([]media.Image, error) {
			img, err := clipboard.ReadPastedImage(ctx, path)
			if err != nil {
				return nil, nil
			}
			return []media.Image{img}, nil
		}, "", text)
		return true
	}
	caption, parts := imagefile.SplitRasterPaste(text)
	if len(parts) == 0 {
		return false
	}
	// A failed raster must never become thousands of text tokens.
	a.readImages(func(ctx context.Context) ([]media.Image, error) {
		return decodeRasterPaste(ctx, parts)
	}, caption, caption)
	return true
}
