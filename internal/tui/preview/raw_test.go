// Purpose: Verify sparse preview layout returns numbered visible rows and preserves scrolling bounds.
// Pattern: Pure presentation contract tests.
// Usage: go test ./internal/tui/preview.
// Related: internal/tui/preview/raw.go, internal/tui/session/file_preview.go.
package preview

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/locale"
)

func TestLayoutVisibleWindow(t *testing.T) {
	p := Layout{Content: "hello\nworld\n"}
	if p.Count(80) != 2 {
		t.Fatal("wrong row count")
	}
	rows := p.Window(80, 1, 1, locale.English)
	if len(rows) != 1 || rows[0].Text != "  2 | world" {
		t.Fatal(rows)
	}
	p.Content = strings.Repeat("x\n", 131072)
	if p.Count(80) != 131072 {
		t.Fatal("large preview row count changed")
	}
	rows = p.Window(80, 131070, 10, locale.English)
	if len(rows) != 2 || !strings.Contains(rows[1].Text, "131072 | x") {
		t.Fatal(rows)
	}
	p.Truncated = true
	if p.Count(80) != 131073 || len(p.Window(80, 131072, 5, locale.English)) != 1 {
		t.Fatal("truncation marker lost")
	}
}
