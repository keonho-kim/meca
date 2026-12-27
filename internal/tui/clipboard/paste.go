// Purpose: Recognize one local raster path in an explicit terminal paste.
// Pattern: Literal input adapter, with no shell evaluation or network URLs.
// Usage: The composer checks candidates before scheduling a bounded snapshot.
// Related: internal/tui/clipboard/file_image.go, internal/tui/session/paste_attachment.go.
package clipboard

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/media/imagefile"
)

// LocalPaste excludes remote and shared sessions from implicit clipboard or file reads.
func LocalPaste() bool {
	return !remoteTerminal() && os.Getenv("SSH_CLIENT") == "" && os.Getenv("TMUX") == "" && os.Getenv("STY") == ""
}

// PastedImagePath accepts a single absolute path, including a file URL or a
// quoted or backslash-escaped filename from a terminal file drop.
func PastedImagePath(text string) string {
	if len(text) > 8192 || strings.ContainsAny(text, "\r\n\x00") {
		return ""
	}
	s := strings.TrimSpace(text)
	if len(s) < 2 {
		return ""
	}
	quoted := (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0]
	if quoted {
		s = s[1 : len(s)-1]
	}
	switch {
	case strings.HasPrefix(s, "file://"):
		u, err := url.Parse(s)
		if err != nil || !localFileURL(u) {
			return ""
		}
		s = u.Path
	case !filepath.IsAbs(s):
		return ""
	case !quoted && strings.Contains(s, "\\"):
		var path strings.Builder
		for i := 0; i < len(s); i++ {
			if s[i] == '\\' {
				i++
				if i == len(s) {
					return ""
				}
			} else if s[i] == ' ' || s[i] == '\t' {
				return ""
			}
			path.WriteByte(s[i])
		}
		s = path.String()
	}
	if !filepath.IsAbs(s) || len(s) > 4096 || strings.ContainsAny(s, "\x00\r\n") {
		return ""
	}
	switch strings.ToLower(filepath.Ext(s)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".tif", ".tiff":
		return s
	}
	return ""
}

// ReadPastedImage only admits a valid, stable file. A path alone is not
// evidence that the user pasted an image.
func ReadPastedImage(ctx context.Context, path string) (media.Image, error) {
	if !LocalPaste() || !filepath.IsAbs(path) {
		return media.Image{}, os.ErrPermission
	}
	data, err := snapshotFile(ctx, path)
	if err != nil {
		return media.Image{}, err
	}
	return imagefile.Decode(ctx, "clipboard-image", data)
}
