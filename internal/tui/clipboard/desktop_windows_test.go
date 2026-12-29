// Purpose: Exercise typed Win32 clipboard formats in a disposable desktop session.
// Pattern: Build-selected platform adapter.
// Usage: Hosted Windows runners opt in, keeping normal tests off the user clipboard.
// Related: internal/tui/clipboard/text_windows.go.
package clipboard

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"
)

func TestWindowsDesktopClipboard(t *testing.T) {
	if os.Getenv("MECA_TEST_WINDOWS_DESKTOP") != "1" {
		t.Skip("requires a disposable desktop")
	}
	const source = "한글 🪟\nSecond line"
	if err := WriteText(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	text, err := ReadText(t.Context(), 1024)
	if err != nil || strings.ReplaceAll(text, "\r\n", "\n") != source {
		t.Fatal("Unicode clipboard round trip", err)
	}
	png := fixturePNG(t)
	if err := publish(t.Context(), pngFormat(), png); err != nil {
		t.Fatal(err)
	}
	snap, err := nativeSelection(t.Context())
	if err != nil || !bytes.HasPrefix(snap.Data, png) {
		t.Fatal("PNG clipboard round trip", err)
	}
	dib := make([]byte, 44)
	binary.LittleEndian.PutUint32(dib, 40)
	binary.LittleEndian.PutUint32(dib[4:], 1)
	binary.LittleEndian.PutUint32(dib[8:], 1)
	binary.LittleEndian.PutUint16(dib[12:], 1)
	binary.LittleEndian.PutUint16(dib[14:], 32)
	dib[42] = 255
	if err := publish(t.Context(), 8, dib); err != nil {
		t.Fatal(err)
	}
	image, err := ReadImage(t.Context())
	if err != nil || image.Width != 1 || image.Height != 1 {
		t.Fatal("bitmap clipboard round trip", err)
	}
}
