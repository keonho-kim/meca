// Purpose: Translate terminal editing keys into grapheme-aware editor operations.
// Pattern: Input Adapter.
// Usage: Use EditKey for fields and EditMessageKey for chat drafts and queued messages.
// Related: internal/tui/input/editor.go, internal/tui/session/keys.go.
package input

import "github.com/gdamore/tcell/v3"

// EditMessageKey preserves the text after the cursor when clearing a draft.
func EditMessageKey(editor *Editor, e *tcell.EventKey) {
	if e.Key() == tcell.KeyCtrlU {
		editor.replace(0, editor.Cursor, "")
		return
	}
	EditKey(editor, e)
}

// EditKey handles field editing, including clearing the entire field with Ctrl+U.
func EditKey(editor *Editor, e *tcell.EventKey) {
	switch e.Key() {
	case tcell.KeyRune:
		editor.Insert(e.Str())
	case tcell.KeyLeft:
		editor.Move(-1)
	case tcell.KeyRight:
		editor.Move(1)
	case tcell.KeyHome, tcell.KeyCtrlA:
		editor.Home()
	case tcell.KeyEnd, tcell.KeyCtrlE:
		editor.End()
	case tcell.KeyBackspace:
		editor.Backspace()
	case tcell.KeyDelete:
		editor.Delete()
	case tcell.KeyCtrlW:
		editor.DeleteWord()
	case tcell.KeyCtrlU:
		editor.Set("")
	case tcell.KeyCtrlK:
		editor.replace(editor.Cursor, len(editor.runes), "")
	case tcell.KeyTab:
		editor.Insert("\t")
	}
}
