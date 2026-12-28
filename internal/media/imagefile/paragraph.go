// Purpose: Recognize standalone raster paragraphs in pasted text and archived requests.
// Pattern: Shared zero-copy classifier with caller-specific validation.
// Usage: The composer decodes full images. A historical memo needs only the caption.
// Related: internal/tui/session/paste_attachment.go, internal/agent/compact/selection.go.
package imagefile

import (
	"bytes"
	"encoding/base64"
	"image"
	"io"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/media"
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

// SplitRasterPaste separates candidate images from captions without decoding pixels.
func SplitRasterPaste(text string) (string, []string) {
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
		payload := block[i:]
		if strings.HasPrefix(payload, "data:image/") {
			header, data, ok := strings.Cut(payload, ",")
			if !ok || !strings.HasSuffix(header, ";base64") {
				continue
			}
			payload = data
		}
		if !rasterHeader(payload) {
			continue
		}
		// One excess item signals rejection. Keep scanning for captions
		// without retaining more references to the encoded images.
		if len(parts) <= media.MaxImages {
			parts = append(parts, payload)
		}
		if i == 0 {
			// The separator after a standalone image belongs to that image.
			caption.WriteString(text[keep:start])
			keep = offset
		} else {
			start += strings.Index(part, block)
			caption.WriteString(text[keep : start+i])
			keep = start + len(block)
		}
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

// HistoricalCaption omits only encoded image paragraphs from a summary.
// Leave literals, ambiguous inputs and invalid encodings intact. Validate the
// stream and its image header without allocating the raster or saving a copy.
func HistoricalCaption(text string) string {
	caption, parts := SplitRasterPaste(text)
	if len(parts) == 0 || len(parts) > media.MaxImages {
		return text
	}
	for _, part := range parts {
		r := base64.NewDecoder(base64.StdEncoding.Strict(), strings.NewReader(part))
		if _, _, err := image.DecodeConfig(r); err != nil {
			return text
		}
		if _, err := io.Copy(io.Discard, r); err != nil {
			return text
		}
	}
	return caption + "\n[image data retained in the original request]"
}
