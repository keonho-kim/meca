// Purpose: Extract complete encoded raster paragraphs at the terminal paste boundary.
// Pattern: Single pass over immutable slices followed by worker-owned decoding.
// Usage: Only the composer classifies attachments. Keep code and inline data literal.
// Related: internal/tui/session/image_paste.go, internal/media/imagefile/decode.go.
package session

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/media"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/media/imagefile"
)

// Sniff only the signature here. The existing worker validates the entire
// image and reports malformed data without submitting it as ordinary text.
func rasterHeader(text string) bool {
	var prefix [12]byte
	if len(text) < 16 {
		return false
	}
	if _, err := base64.StdEncoding.Decode(prefix[:], []byte(text[:16])); err != nil {
		return false
	}
	_, format, _ := image.DecodeConfig(bytes.NewReader(prefix[:]))
	return format != ""
}

func splitRasterPaste(text string) (string, []string) {
	if strings.Contains(text, "```") || strings.Contains(text, "~~~") {
		return text, nil
	}
	var caption strings.Builder
	var parts []string
	offset, keep := 0, 0
	for part := range strings.SplitAfterSeq(text, "\n\n") {
		start := offset
		offset += len(part)
		block := strings.TrimSpace(part)
		head, _, wrapped := strings.Cut(block, "\n")
		i := 0
		if wrapped {
			i = strings.LastIndexAny(head, " \t") + 1
			if i > 0 && strings.ContainsAny(head[:i], "`=\"'<>:") {
				continue
			}
		} else if strings.Contains(block, " ") || strings.Contains(block, "\t") {
			continue
		}
		if !rasterHeader(block[i:]) {
			continue
		}
		parts = append(parts, block[i:])
		if len(parts) > media.MaxImages {
			return "", parts
		}
		start += strings.Index(part, block)
		caption.WriteString(text[keep : start+i])
		keep = start + len(block)
	}
	if len(parts) == 0 {
		return text, nil
	}
	caption.WriteString(text[keep:])
	if strings.TrimSpace(caption.String()) == "" {
		return "", parts
	}
	return caption.String(), parts
}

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
	caption, parts := splitRasterPaste(text)
	if len(parts) == 0 {
		return false
	}
	a.readImages(func(ctx context.Context) ([]media.Image, error) {
		return decodeRasterPaste(ctx, parts)
	}, caption, text)
	return true
}
