// Purpose: Exercise native Linux clipboard and file input in the composer.
// Pattern: Terminal event tests using local file fixtures.
// Usage: Run the session tests on Linux without a host clipboard.
// Related: internal/tui/clipboard/paste.go, internal/tui/session/paste_attachment.go.
package session

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/media/imagefile"
)

func TestLinuxPasteClipboardAndPaths(t *testing.T) {
	for _, key := range []string{"SSH_CONNECTION", "SSH_TTY", "SSH_CLIENT", "TMUX", "STY"} {
		t.Setenv(key, "")
	}
	a := screenFixture(t)
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewGray(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	a.opts.ReadImage = func(ctx context.Context) (media.Image, error) {
		return imagefile.Decode(ctx, "capture", pngData.Bytes())
	}
	checkImage := func() {
		t.Helper()
		if !a.imagePasteBusy {
			t.Fatal("paste did not request an image")
		}
		a.receive(<-a.events)
		if len(a.compose.images) != 1 || !bytes.Equal(a.compose.images[0].Data, pngData.Bytes()) || a.compose.editor.String() != "caption" {
			t.Fatal("lost the capture or changed the caption")
		}
		a.clearDraftImages()
	}
	a.compose.editor.Set("caption")
	a.pasteBoundary(true)
	a.pasteBoundary(false)
	checkImage()
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "v", tcell.ModAlt))
	checkImage()

	dir := t.TempDir()
	file := filepath.Join(dir, "한글 screenshot.png")
	if err := os.WriteFile(file, pngData.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	paste := func(text string) {
		a.pasteBoundary(true)
		typeInput(a, text)
		a.pasteBoundary(false)
	}
	for _, text := range []string{file, `"` + file + `"`, "file://" + filepath.ToSlash(file)} {
		paste(text)
		checkImage()
	}
	for _, text := range []string{`C:\Pictures\image.png`, `D:/Pictures/image.png`, "view " + file, file + " " + file} {
		a.compose.editor.Set("")
		paste(text)
		if a.imagePasteBusy {
			a.receive(<-a.events)
		}
		if a.compose.editor.String() != text || len(a.compose.images) != 0 {
			t.Fatal("changed literal text", text)
		}
	}
}
