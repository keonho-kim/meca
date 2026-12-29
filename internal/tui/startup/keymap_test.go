// Purpose: Verify the conversation picker wraps hints without hiding its first selectable entry.
// Pattern: Virtual terminal layout tests.
// Usage: go test ./internal/tui/startup -run TestPickerKeymap.
// Related: internal/tui/startup/resume.go, internal/tui/view/keymap.go.
package startup

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/config"
)

func TestPickerKeymapWrap(t *testing.T) {
	for _, test := range []struct{ width, height, rows int }{{80, 12, 1}, {28, 12, 2}, {28, 6, 1}} {
		screen := emptyPicker(t, test.width, test.height, config.LanguageEnglish)
		row := func(y int) string {
			var text strings.Builder
			for x := 0; x < test.width; x++ {
				value, _, _ := screen.Get(x, y)
				text.WriteString(value)
			}
			return text.String()
		}
		keys := ""
		for y := test.height - test.rows; y < test.height; y++ {
			keys += row(y)
		}
		choice := row(2)
		if !strings.Contains(choice, "New conversation") || !strings.Contains(keys, "Enter") {
			t.Fatalf("%+v: choice=%q keys=%q", test, choice, keys)
		}
		if test.height > 6 {
			for _, key := range []string{"Esc", "Enter", "↑/↓"} {
				if !strings.Contains(keys, key) {
					t.Fatalf("%+v: hint %s omitted: %q", test, key, keys)
				}
			}
		}
	}
}
