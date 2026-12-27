// Purpose: Verify Unicode editing, navigation and immutable input snapshots.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tui/input.
// Related: internal/tui/input/editor.go, internal/tui/input/navigation.go, internal/tui/input/layout.go.
package input

import (
	"testing"
)

func TestLiteralAtInputAndUnicodeEditing(t *testing.T) {
	var e Editor
	e.Insert("읽기 @src/au 뒤")
	e.Home()
	e.Insert("한")
	e.Backspace()
	if e.String() != "읽기 @src/au 뒤" {
		t.Fatal(e.String())
	}
}

func TestGraphemeEditing(t *testing.T) {
	for _, value := range []string{"a\u0301", "👩‍💻", "🇰🇷", "한"} {
		var e Editor
		e.Set("x" + value)
		e.Backspace()
		if e.String() != "x" {
			t.Fatalf("backspace split %q: %q", value, e.String())
		}
		e.Set(value + "x")
		e.Home()
		e.Delete()
		if e.String() != "x" {
			t.Fatalf("delete split %q: %q", value, e.String())
		}
		e.Set("x" + value)
		e.Move(-1)
		e.Insert("!")
		if e.String() != "x!"+value {
			t.Fatalf("cursor split %q: %q", value, e.String())
		}
	}
}

func TestSnapshotPreservesPublishedWindowAcrossEdits(t *testing.T) {
	var editor Editor
	editor.Set("한글 abc")
	editor.SetPrefix("> [IMAGE:1] ")
	old := editor.Window(80, 6)
	editor.Insert("!")
	if editor.String() != "한글 abc!" || editor.Window(80, 6).Source != "> [IMAGE:1] 한글 abc!" {
		t.Fatal("append changed the body or prefix")
	}
	withBang := editor.Window(80, 6)
	editor.Insert("가")
	editor.Backspace()
	editor.Backspace()
	editor.Insert("?")
	if withBang.Source != "> [IMAGE:1] 한글 abc!" || editor.String() != "한글 abc?" {
		t.Fatal("editing overwrote the previous input")
	}
	editor.Backspace()
	editor.Move(-1)
	editor.Insert("x")
	if editor.String() != "한글 abxc" {
		t.Fatal(editor.String())
	}
	editor.SetPrefix("")
	if editor.Window(80, 6).Source != "> 한글 abxc" || old.Source != "> [IMAGE:1] 한글 abc" {
		t.Fatal("a published immutable window changed")
	}
}
