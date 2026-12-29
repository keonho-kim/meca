// Purpose: Verify forwarded terminal shortcuts and ordinary pasted text.
// Pattern: Build-selected platform adapter.
// Usage: Run without reading or modifying the host clipboard.
// Related: internal/tui/session/keys.go.
package session

import (
	"context"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/agent/media"
)

func TestLocalClipboardControlKey(t *testing.T) {
	a := screenFixture(t)
	image, _ := media.New("clipboard.png", "image/png", "png", 1, 1, []byte("snapshot"))
	a.opts.ReadImage = func(context.Context) (media.Image, error) { return image, nil }
	a.modifiers = func() tcell.ModMask { return tcell.ModAlt }
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "√", 0))
	a.receive(<-a.events)
	a.workers.Wait()
	if len(a.compose.images) != 1 {
		t.Fatal("Option+V did not attach")
	}
	a.clearDraftImages()
	if localWindows() {
		t.Setenv("SSH_CONNECTION", "fixture")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlV, "", tcell.ModCtrl))
	if a.imagePasteBusy {
		a.receive(<-a.events)
		a.workers.Wait()
	}
	if (len(a.compose.images) > 0) != localMac() || a.compose.editor.String() != "" {
		t.Fatal("unexpected Ctrl+V behavior")
	}
}

func TestForwardedPasteKeysDoNotReadClipboardOrTypeV(t *testing.T) {
	if localWindows() {
		t.Setenv("SSH_CONNECTION", "fixture")
	}
	a := screenFixture(t)
	a.compose.editor.Set("draft")
	a.opts.ReadImage = func(context.Context) (media.Image, error) {
		t.Error("a forwarded shortcut read the clipboard")
		return media.Image{}, nil
	}
	for _, key := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyRune, "V", tcell.ModCtrl|tcell.ModShift),
		tcell.NewEventKey(tcell.KeyRune, "v", tcell.ModMeta),
	} {
		a.keyEvent(key)
		if a.imagePasteBusy || a.compose.editor.String() != "draft" {
			t.Fatalf("shortcut changed draft before receiving a paste: %s", key.Name())
		}
	}
	a.pasteBoundary(true)
	typeInput(a, " vV")
	a.pasteBoundary(false)
	if a.imagePasteBusy || a.compose.editor.String() != "draft vV" {
		t.Fatal("ordinary paste did not preserve the supplied text")
	}
}
