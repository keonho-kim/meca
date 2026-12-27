// Purpose: Verify file selections and directory names remain visible as focus changes.
// Pattern: Virtual terminal presentation contract tests.
// Usage: go test ./internal/tui/session -run TestFileRows.
// Related: internal/tui/session/render_files.go, internal/tui/view/files.go.
package session

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/fileview"
)

func TestFileRowsPreserveSelectedPaths(t *testing.T) {
	a := screenFixture(t)
	a.page = "files"
	a.files.browser.Open(".", []fileview.Entry{{Name: "src", Directory: true}, {Name: "server.go"}, {Name: "문서", Directory: true}, {Name: "설명.md"}}, false)
	a.files.browser.Selected["src/"] = true
	a.files.browser.Selected["설명.md"] = true
	for _, focus := range []int{0, 1} {
		a.files.browser.Current().Index = focus
		a.render()
		for i, want := range []string{"✓ src/", "○ server.go", "○ 문서/", "✓ 설명.md"} {
			y := 3 + i
			if got := strings.TrimSpace(screenLine(a.screen, y, a.opts.Config.UI.ColumnWidth)); !strings.Contains(got, want) {
				t.Fatalf("row %d: %q; want %q", i, got, want)
			}
		}
	}
}

func TestFileFindCyclesWithoutEditingDraft(t *testing.T) {
	a := screenFixture(t)
	a.page = "files"
	a.files.browser.Open(".", []fileview.Entry{{Name: "docs", Directory: true}, {Name: "alpha.go"}, {Name: "beta.go"}}, false)
	a.compose.editor.Set("Keep this draft")
	typeInput(a, "/GO")
	if a.files.matchesCurrent() {
		t.Fatal("uppercase matched lowercase name")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlU, "", 0))
	typeInput(a, "go")
	if p, _ := a.files.browser.Target(); p != "alpha.go" {
		t.Fatal(p)
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyDown, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if p, _ := a.files.browser.Target(); p != "beta.go" || a.page != "files" || a.files.find != "" || a.compose.editor.String() != "Keep this draft" {
		t.Fatal(p)
	}
}
