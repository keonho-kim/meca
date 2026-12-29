// Purpose: Verify Windows terminal paste semantics without accessing a desktop clipboard.
// Pattern: Build-selected platform adapter.
// Usage: Exercise shortcuts, literal text, AltGr and remote terminal isolation.
// Related: internal/tui/session/clipboard_windows.go.
package session

import (
	"context"
	"os"

	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestWindowsTerminalKeys(t *testing.T) {
	for _, key := range []string{"SSH_CLIENT", "SSH_CONNECTION", "SSH_TTY", "STY", "TMUX"} {
		t.Setenv(key, "")
	}
	a := screenFixture(t)
	for _, ev := range []*tcell.EventKey{tcell.NewEventKey(tcell.KeyCtrlV, "", tcell.ModCtrl), tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModShift), tcell.NewEventKey(tcell.KeyRune, "V", tcell.ModCtrl|tcell.ModShift)} {
		if !windowsPasteKey(ev) {
			t.Fatal(ev.Name())
		}
	}
	if windowsPasteKey(tcell.NewEventKey(tcell.KeyRune, "@", tcell.ModCtrl|tcell.ModAlt)) {
		t.Fatal("AltGr became a shortcut")
	}
	if !commandCopy(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModCtrl)) {
		t.Fatal("missing copy key")
	}
	a.startTextPaste(func(context.Context, int) (string, error) { return "!exit\r\n두 번째 줄", nil })
	a.receive(<-a.events)
	if a.exit || a.compose.editor.String() != "!exit\n두 번째 줄" {
		t.Fatal(a.compose.editor.String())
	}
	a.startTextPaste(func(context.Context, int) (string, error) { return "old", nil })
	a.compose.editor.Set("new")
	a.receive(<-a.events)
	if a.compose.editor.String() != "new" || a.stopNotice == "" {
		t.Fatal("late read changed the draft")
	}
	a.stopNotice = ""
	a.startTextPaste(func(context.Context, int) (string, error) { return "", os.ErrPermission })
	a.receive(<-a.events)
	if a.compose.editor.String() != "new" || a.stopNotice == "" {
		t.Fatal("unreported clipboard failure")
	}
	t.Setenv("SSH_CONNECTION", "remote")
	if a.windowsPaste(tcell.NewEventKey(tcell.KeyCtrlV, "", tcell.ModCtrl)) {
		t.Fatal("remote host clipboard access")
	}
}
