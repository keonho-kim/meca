// Purpose: Exercise Linux clipboard input and WSL path conversion in the composer.
// Pattern: Terminal event tests with an isolated WSL path resolver.
// Usage: Run the session tests on Linux without a host clipboard.
// Related: internal/tui/clipboard/wsl.go, internal/tui/session/paste_attachment.go.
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

func TestLinuxPasteClipboardAndWSLPaths(t *testing.T) {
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
	a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlV, "", tcell.ModCtrl))
	checkImage()
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "V", tcell.ModCtrl|tcell.ModShift))
	checkImage()

	dir := t.TempDir()
	file := filepath.Join(dir, "한글 screenshot.png")
	if err := os.WriteFile(file, pngData.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	const drive = `D:\Pictures\한글 screenshot.png`
	const resolver = `#!/bin/sh
[ "$#" = 3 ] && [ "$1" = -a ] && [ "$2" = -u ] && [ "$3" = "$DRIVE_IMAGE" ] || exit 1
printf '%s\n' "$LOCAL_IMAGE"
`
	if err := os.WriteFile(filepath.Join(dir, "wslpath"), []byte(resolver), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("WSL_DISTRO_NAME", "Test")
	t.Setenv("DRIVE_IMAGE", drive)
	t.Setenv("LOCAL_IMAGE", file)
	paste := func(text string) {
		a.pasteBoundary(true)
		typeInput(a, text)
		a.pasteBoundary(false)
	}
	for _, text := range []string{drive, `"` + drive + `"`, "D:/Pictures/한글 screenshot.png", "file:///D:/Pictures/한글%20screenshot.png"} {
		paste(text)
		checkImage()
	}
	for _, text := range []string{`C:\missing.png`, `\\server\capture.png`, `D:relative.png`, "view " + drive, drive + " " + drive} {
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
