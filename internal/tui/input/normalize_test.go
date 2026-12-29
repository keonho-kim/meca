// Purpose: Verify key normalization and exit shortcuts.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tui/input.
// Related: internal/tui/input/normalize.go, internal/tui/input/exit.go.
package input

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestNormalizeKey(t *testing.T) {
	for _, test := range []struct {
		text string
		mod  tcell.ModMask
		want tcell.Key
	}{
		{"o", tcell.ModCtrl, tcell.KeyCtrlO},
		{"O", tcell.ModRCtrl, tcell.KeyCtrlO},
		{"u", tcell.ModLCtrl, tcell.KeyCtrlU},
		{"o", 0, tcell.KeyRune},
		{"o", tcell.ModMeta, tcell.KeyRune},
		{"o", tcell.ModCtrl | tcell.ModShift, tcell.KeyRune},
		{"o", tcell.ModCtrl | tcell.ModAlt, tcell.KeyRune},
		{"한", tcell.ModCtrl, tcell.KeyRune},
	} {
		original := tcell.NewEventKeyEx(tcell.KeyRune, test.text, test.mod, false, tcell.KeyO, 3)
		normalized := NormalizeKey(original)
		if normalized.Key() != test.want || normalized.Modifiers() != test.mod || normalized.Pressed() || normalized.Physical() != original.Physical() || normalized.Repeat() != 3 {
			t.Fatalf("%s %v: %+v", test.text, test.mod, normalized)
		}
		if test.want == tcell.KeyRune && normalized != original {
			t.Fatal("ordinary text or another shortcut was changed")
		}
	}
}

func TestExitKey(t *testing.T) {
	for _, test := range []struct {
		event *tcell.EventKey
		want  bool
	}{
		{tcell.NewEventKey(tcell.KeyCtrlC, "", 0), true},
		{tcell.NewEventKeyEx(tcell.KeyRune, "c", tcell.ModCtrl, true, tcell.KeyC, 1), true},
		{tcell.NewEventKeyEx(tcell.KeyRune, "c", tcell.ModCtrl, false, tcell.KeyC, 1), false},
		{tcell.NewEventKey(tcell.KeyRune, "c", 0), false},
		{tcell.NewEventKeyEx(tcell.KeyRune, "c", tcell.ModCtrl|tcell.ModShift, true, tcell.KeyC, 1), false},
		{tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModMeta), false},
		{tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModAlt), false},
	} {
		if got := ExitKey(test.event); got != test.want {
			t.Fatalf("%s exit=%t; want %t", test.event.Name(), got, test.want)
		}
	}
}
