// Purpose: Recognize one local raster path in an explicit terminal paste.
// Pattern: Literal input adapter, with no shell evaluation or network URLs.
// Usage: The composer checks candidates before scheduling a bounded snapshot.
// Related: internal/tui/clipboard/file_image.go, internal/tui/session/paste_attachment.go.
package clipboard

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/media/imagefile"
	"github.com/keonho-kim/meca/internal/platform"
)

// LocalPaste excludes remote and shared sessions from implicit clipboard or file reads.
func LocalPaste() bool {
	return !remoteTerminal() && os.Getenv("TMUX") == "" && os.Getenv("STY") == ""
}

// PastedImagePath parses a single candidate without doing I/O on the event loop.
// Keep Windows separators intact until the worker can check for WSL.
func PastedImagePath(text string) string {
	if len(text) > 8192 {
		return ""
	}
	s := strings.TrimSpace(text)
	if len(s) < 2 || strings.ContainsAny(s, "\r\n\x00") {
		return ""
	}
	quoted := (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0]
	if quoted {
		s = s[1 : len(s)-1]
	}
	switch {
	case strings.HasPrefix(s, "file://"):
		s = localFilePath(s)
	case !filepath.IsAbs(s) && !windowsDrivePath(s):
		return ""
	case runtime.GOOS == "windows" && !windowsDrivePath(s):
		return ""
	case runtime.GOOS != "windows" && filepath.IsAbs(s) && !quoted && strings.Contains(s, "\\"):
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
	if !platform.ValidPath(s) || len(s) > 4096 || strings.ContainsAny(s, "\x00\r\n") || strings.HasPrefix(s, "//") {
		return ""
	}
	switch strings.ToLower(filepath.Ext(s)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".tif", ".tiff":
		return s
	}
	return ""
}

func windowsDrivePath(s string) bool {
	if (runtime.GOOS != "linux" && runtime.GOOS != "windows") || len(s) < 3 || s[1] != ':' || (s[2] != '\\' && s[2] != '/') {
		return false
	}
	drive := s[0]
	return (drive >= 'A' && drive <= 'Z' || drive >= 'a' && drive <= 'z') &&
		!strings.ContainsAny(s[2:], ":*?\"<>|")
}

// ReadPastedImage only admits a valid, stable file. A path alone is not
// evidence that the user pasted an image.
func ReadPastedImage(ctx context.Context, path string) (media.Image, error) {
	if !LocalPaste() {
		return media.Image{}, os.ErrPermission
	}
	data, err := snapshotFile(ctx, path)
	if err != nil {
		return media.Image{}, err
	}
	return imagefile.Decode(ctx, "clipboard-image", data)
}
