// Purpose: Extract complete encoded raster paragraphs at the terminal paste boundary.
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

func (a *app) attachEncodedPaste(text string) bool {
	draft := a.compose.editor.String()
	if strings.Count(draft, "```")%2 != 0 || strings.Count(draft, "~~~")%2 != 0 {
		return false
	}
	caption, parts := imagefile.SplitRasterPaste(text)
	if len(parts) == 0 {
		return false
	}
	a.readImages(func(ctx context.Context) ([]media.Image, error) {
		return decodeRasterPaste(ctx, parts)
	}, caption, text)
	return true
}
