// Purpose: Recognize a complete raster payload pasted as terminal text.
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

// Only a standalone, wrapped clipboard value is a candidate. Source code,
// explicit data URLs and literal text supplied over the API are unchanged.
func encodedRaster(text string) []byte {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "\n") {
		return nil
	}
	// Reject ordinary multi-line pastes without allocating their decoded size.
	var prefix [12]byte
	if len(text) < 16 {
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

func (a *app) attachEncodedPaste(text string) bool {
	if strings.Count(a.compose.editor.String(), "```")%2 != 0 {
		return false
	}
	data := encodedRaster(text)
	if data == nil {
		return false
	}
	a.readAttachment(func(ctx context.Context) (media.Image, error) {
		return imagefile.Decode(ctx, "clipboard", data)
	})
	return true
}
