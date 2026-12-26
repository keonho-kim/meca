// Purpose: Recognize complete encoded raster paragraphs pasted as terminal text.
// Pattern: Clipboard adapter at the bracketed paste boundary.
// Usage: Keep inline data, code blocks and ordinary text in the composer.
// Related: internal/tui/session/image_paste.go, internal/media/imagefile/decode.go.
package session

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/media/imagefile"
)

// Only a full encoded image paragraph is eligible. Image signatures and dimensions
// are checked before handing the data to the bounded decoder.
func encodedRaster(text string) []byte {
	text = strings.TrimSpace(text)

	// Reject ordinary multi-line pastes without allocating their decoded size.
	var prefix [12]byte
	if len(text) < 16 || len(text) > base64.StdEncoding.EncodedLen(media.MaxBytes)+strings.Count(text, "\n")+strings.Count(text, "\r") {
		return nil
	}
	if _, err := base64.StdEncoding.Decode(prefix[:], []byte(text[:16])); err != nil {
		return nil
	}
	if _, format, _ := image.DecodeConfig(bytes.NewReader(prefix[:])); format == "" {
		return nil
	}
	data, err := base64.StdEncoding.Strict().DecodeString(text)
	if err != nil {
		return nil
	}
	if _, _, err = image.DecodeConfig(bytes.NewReader(data)); err != nil {
		return nil
	}
	return data
}

// A terminal may paste an image alone or with surrounding prose. Consume
// only a complete paragraph ending, leaving separators and the caption intact.
func splitRasterPaste(text string) (string, []byte) {
	if strings.Contains(text, "```") || strings.Contains(text, "~~~") {
		return text, nil
	}
	offset := 0
	for part := range strings.SplitAfterSeq(text, "\n\n") {
		block := strings.TrimSpace(part)
		head, _, wrapped := strings.Cut(block, "\n")
		if wrapped || !strings.ContainsAny(block, " \t") {
			i := strings.LastIndexAny(head, " \t") + 1
			if i == 0 || !strings.ContainsAny(head[:i], "`=\"'<>:") {
				if data := encodedRaster(block[i:]); data != nil {
					if len(block) == len(strings.TrimSpace(text)) && i == 0 {
						return "", data
					}
					start := offset + strings.Index(part, block)
					return text[:start+i] + text[start+len(block):], data
				}
			}
		}
		offset += len(part)
	}
	return text, nil
}

func (a *app) attachEncodedPaste(text string) bool {
	if strings.Count(a.compose.editor.String(), "```")%2 != 0 || strings.Count(a.compose.editor.String(), "~~~")%2 != 0 {
		return false
	}
	var parts [][]byte
	caption := text
	for len(parts) <= media.MaxImages {
		rest, data := splitRasterPaste(caption)
		if data == nil {
			break
		}
		caption = rest
		parts = append(parts, data)
	}
	if len(parts) == 0 {
		return false
	}
	if a.imagePasteBusy {
		a.stopNotice = a.language.Text("Draft changed; paste the image again")
		return false
	}
	a.readImages(func(ctx context.Context) ([]media.Image, error) {
		var out []media.Image
		for _, data := range parts {
			img, err := imagefile.Decode(ctx, "clipboard", data)
			if err != nil {
				return nil, err
			}
			out = append(out, img)
			if err = media.CheckInput(out); err != nil {
				return nil, err
			}
		}
		return out, nil
	}, caption, text)
	return true
}
