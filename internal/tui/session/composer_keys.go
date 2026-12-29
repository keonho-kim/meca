// Purpose: Apply editing, input recall and request admission keys to the active composer.
// Pattern: Focused keyboard handler.
// Usage: keyEvent dispatches chat and file-composer keys after global and modal handlers.
// Related: internal/tui/session/keys.go, internal/tui/session/focus.go, internal/tui/session/pending_edit_keys.go.
package session

import (
	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/tui/input"
)

// The legacy Escape + CR sequence arrives as Ctrl+Alt+M. Normalize it
// only in a composer, after bracketed paste and before queue editing.
func (a *app) composerShortcut(e *tcell.EventKey) *tcell.EventKey {
	mod := e.Modifiers()
	if e.Key() == tcell.KeyCtrlJ || e.Key() == tcell.KeyLF ||
		e.Key() == tcell.KeyEnter && mod&tcell.ModAlt != 0 ||
		e.Key() == tcell.KeyRune && mod&tcell.ModCtrl != 0 && mod&(tcell.ModAlt|tcell.ModShift) != 0 && (e.Str() == "m" || e.Str() == "M") {
		return tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModShift)
	}
	if a.modifiers != nil && e.Modifiers() == 0 {
		switch e.Key() {
		case tcell.KeyEnter:
			if a.modifiers()&(tcell.ModShift|tcell.ModAlt) != 0 {
				e = tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModShift)
			}
		case tcell.KeyUp, tcell.KeyDown:
			if a.modifiers() == tcell.ModAlt {
				e = tcell.NewEventKey(e.Key(), "", tcell.ModAlt)
			}
		case tcell.KeyRune:
			// The standard Mac layout emits a radical for Option+V. Never
			// interpret pasted text or an unmodified radical as a shortcut.
			if e.Str() == "√" && a.modifiers() == tcell.ModAlt {
				e = tcell.NewEventKey(tcell.KeyRune, "v", tcell.ModAlt)
			}
		}
	}

	return e
}

func historyModifier(mod tcell.ModMask) bool {
	switch mod & (tcell.ModAlt | tcell.ModMeta | tcell.ModCtrl | tcell.ModShift) {
	case tcell.ModAlt, tcell.ModCtrl, tcell.ModMeta:
		return true
	}
	return false
}

func (a *app) composerKey(e *tcell.EventKey, focus focusKind) {
	if e.Modifiers()&tcell.ModCtrl != 0 && (e.Key() == tcell.KeyPgUp || e.Key() == tcell.KeyPgDn) {
		delta := -1
		if e.Key() == tcell.KeyPgDn {
			delta = 1
		}
		if a.chat.output.PageDetails(delta) {
			a.cancelToolDetail()
			return
		}
	}
	if (e.Key() == tcell.KeyUp || e.Key() == tcell.KeyDown) && historyModifier(e.Modifiers()) {
		delta := -1
		if e.Key() == tcell.KeyDown {
			delta = 1
		}
		a.compose.recall(delta)
		a.refreshHints()
		return
	}
	if e.Key() == tcell.KeyTab && e.Modifiers()&tcell.ModShift == 0 && !a.compose.commandOpen && a.work.state.agent() && a.work.state.active() && !a.paste {
		if focus == focusFileInput {
			a.confirmFileInput(true)
		} else {
			a.reserveInput()
		}
		return
	}
	if focus == focusFileInput && (e.Key() == tcell.KeyBacktab || e.Key() == tcell.KeyTab && e.Modifiers()&tcell.ModShift != 0) {
		a.files.browser.Input = false
		return
	}
	if a.hintKey(e) {
		return
	}
	switch e.Key() {
	case tcell.KeyEnter:
		if a.paste || e.Modifiers()&tcell.ModShift != 0 {
			a.compose.editor.Insert("\n")
			a.refreshHints()
		} else {
			if focus == focusFileInput {
				a.confirmFileInput(false)
			} else {
				a.submit()
			}
		}
		return
	case tcell.KeyUp:
		w, _ := a.screen.Size()
		a.compose.editor.MoveVertical(-1, w)
		return
	case tcell.KeyDown:
		w, _ := a.screen.Size()
		a.compose.editor.MoveVertical(1, w)
		return
	case tcell.KeyPgUp:
		w, h := a.screen.Size()
		a.scroll(-max(1, a.chatHeight(w, a.bodyHeight(h))), w, a.chatHeight(w, a.bodyHeight(h)))
		return
	case tcell.KeyPgDn:
		w, h := a.screen.Size()
		a.scroll(max(1, a.chatHeight(w, a.bodyHeight(h))), w, a.chatHeight(w, a.bodyHeight(h)))
		return
	}
	input.EditMessageKey(&a.compose.editor, e)
	a.refreshHints()
}
