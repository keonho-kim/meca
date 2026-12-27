// Purpose: Route image paste and remove the last attachment at the start of the composer.
// Pattern: Composer keyboard adapter.
// Usage: keyEvent calls imageKey before queued-editor handling.
// Related: internal/tui/session/image_paste.go, internal/tui/session/keys.go.
package session

import (
	"runtime"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/agent/media"
)

func imagePasteKey(e *tcell.EventKey, goos string) bool {
	mods := e.Modifiers()
	return e.Key() == tcell.KeyRune && (e.Str() == "v" || e.Str() == "V") && mods == tcell.ModAlt || goos == "darwin" && e.Key() == tcell.KeyCtrlV && (mods == 0 || mods == tcell.ModCtrl)
}

func (a *app) imageKey(e *tcell.EventKey) bool {
	if !a.focus().composer() {
		return false
	}
	if imagePasteKey(e, runtime.GOOS) {
		a.pasteImage(false)
		return true
	}
	// Some Linux terminals forward the shortcut instead of a paste event.
	// Bracketed text never reaches this handler, even if it contains Ctrl+V.
	if runtime.GOOS == "linux" && forwardedPaste(e) {
		return a.attachTerminalPaste("")
	}
	if e.Key() != tcell.KeyBackspace || len(a.compose.images) == 0 {
		return false
	}
	modifiers := e.Modifiers()
	if modifiers != tcell.ModAlt && (modifiers != 0 || a.compose.editor.Cursor != 0) {
		return false
	}
	last := len(a.compose.images) - 1
	a.compose.images[last] = media.Image{}
	a.compose.images = a.compose.images[:last]
	if last == 0 {
		a.compose.images = nil
	}
	return true
}

func forwardedPaste(e *tcell.EventKey) bool {
	mods := e.Modifiers()
	if e.Key() == tcell.KeyCtrlV {
		return mods == 0 || mods == tcell.ModCtrl || mods == tcell.ModCtrl|tcell.ModShift
	}
	return e.Key() == tcell.KeyRune && mods == tcell.ModCtrl|tcell.ModShift && (e.Str() == "v" || e.Str() == "V")
}
