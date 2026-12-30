// Purpose: Verify Markdown preview content, format toggling and contextual help.
// Pattern: Virtual terminal workflow tests.
// Usage: go test ./internal/tui/session -run 'TestMarkdownFilePreview|TestLiteralFilePreview'.
// Related: internal/tui/session/file_preview.go, internal/tui/view/file_preview.go, internal/tui/preview/state.go.
package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/fileview"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/tui/preview"
)

func TestMarkdownFilePreviewRenderingAndToggle(t *testing.T) {
	for _, full := range []bool{false, true} {
		a := fixture(t)
		a.language = locale.English
		if full {
			a.language = locale.Korean
		}
		content := "# Viewer title\n\n**strong** body\n\n```mermaid\ngraph TD\nA --> B\n```\n"
		if err := os.WriteFile(filepath.Join(a.opts.Session.ProjectRoot, "README.MD"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		a.openFiles(".")
		finishBrowserIO(t, a)
		key := tcell.KeyTab
		if full {
			key = tcell.KeyEnter
		}
		a.keyEvent(tcell.NewEventKey(key, "", 0))
		renderPreview(t, a)
		renderPreview(t, a)
		shown := strings.Join(screenRows(a, 24-a.footerRows), "\n")
		if !strings.Contains(shown, "Viewer title") || strings.Contains(shown, "# Viewer title") || strings.Contains(shown, "**strong**") || !strings.Contains(shown, "A --> B") {
			t.Fatalf("full=%v: Markdown not rendered or Mermaid source missing: %s", full, shown)
		}
		assertPreviewHeadingVisible(t, a, "Viewer title")
		if labels := keymapLabels(t, a); labels["Shift+R"] != a.language.Text("Show raw") {
			t.Fatalf("Markdown preview toggle hint missing: %v", labels)
		}
		if !strings.Contains(footerKeyText(a), "Shift+R") {
			t.Fatal("preview toggle is hidden in the actual footer")
		}
		a.runes("r")
		if a.files.filePreview.Raw {
			t.Fatal("unmodified lowercase r toggled the preview")
		}
		for _, toggle := range []*tcell.EventKey{
			tcell.NewEventKey(tcell.KeyRune, "R", 0),
			tcell.NewEventKeyEx(tcell.KeyRune, "R", tcell.ModShift, true, tcell.KeyR, 1),
			tcell.NewEventKeyEx(tcell.KeyRune, "r", tcell.ModShift, true, tcell.KeyR, 1),
		} {
			revision := a.files.previewRevision
			a.keyEvent(toggle)
			renderPreview(t, a)
			shown = strings.Join(screenRows(a, 24-a.footerRows), "\n")
			if a.files.filePreview.Full != full || !strings.Contains(shown, "# Viewer title") || !strings.Contains(shown, "**strong**") {
				t.Fatalf("key=%v: format toggle changed pane size or lost raw source: %s", toggle, shown)
			}
			if a.files.previewRevision != revision || a.files.reads.Preview.Running() {
				t.Fatal("format toggle reread the file instead of reusing its content")
			}
			if labels := keymapLabels(t, a); labels["Shift+R"] != a.language.Text("Render") {
				t.Fatal(labels)
			}
			a.keyEvent(toggle)
			renderPreview(t, a)
			assertPreviewHeadingVisible(t, a, "Viewer title")
		}
	}
}

func assertPreviewHeadingVisible(t *testing.T, a *app, title string) {
	t.Helper()
	w, h := a.screen.Size()
	for y := 2; y < h-a.footerRows; y++ {
		line := screenLine(a.screen, y, w)
		if strings.Contains(line, title) {
			return
		}
	}
	t.Fatal("rendered heading was not visible")
}

func TestLiteralFilePreviewHasNoFormatToggle(t *testing.T) {
	a := fixture(t)
	a.page = "files"
	a.files.filePreview = &preview.State{Path: "source.go", Content: "**literal source**", Full: true}
	for _, key := range []*tcell.EventKey{tcell.NewEventKey(tcell.KeyRune, "R", 0), tcell.NewEventKeyEx(tcell.KeyRune, "r", tcell.ModShift, true, tcell.KeyR, 1)} {
		a.keyEvent(key)
		if !a.files.filePreview.Full || keymapLabels(t, a)["Shift+R"] != "" {
			t.Fatal("format key changed a literal preview or advertised Markdown controls")
		}
	}
}

func TestMarkdownFilePreviewRefreshPreservesModeAndPosition(t *testing.T) {
	a := fixture(t)
	a.page, a.files.previewRevision = "files", 7
	a.files.filePreview = &preview.State{Path: "guide.md", Content: strings.Repeat("**before**\n", 50), Raw: true, Offset: 8, Loading: true}
	renderPreview(t, a)
	if a.files.filePreview.Offset != 8 {
		t.Fatal("loading reset the existing read position")
	}
	a.receiveFilePreview(notice{PreviewRevision: 7, FilePreview: &fileview.Preview{Path: "guide.md", Content: "# New heading\n\n" + strings.Repeat("**updated**\n", 50)}})
	renderPreview(t, a)
	shown := strings.Join(screenRows(a, 24-a.footerRows), "\n")
	if !a.files.filePreview.Raw || a.files.filePreview.Full || a.files.filePreview.Offset != 8 || !strings.Contains(shown, "**updated**") || strings.Contains(shown, "before") {
		t.Fatalf("refreshed preview lost mode, source or position: %s", shown)
	}
	a.keyEvent(tcell.NewEventKeyEx(tcell.KeyRune, "R", tcell.ModShift, true, tcell.KeyR, 1))
	renderPreview(t, a)
	assertPreviewHeadingVisible(t, a, "New heading")
}

func TestMarkdownFilePreviewShortcutLeavesInputEditable(t *testing.T) {
	a := fixture(t)
	a.compose.editor.Set("draft ")
	a.keyEvent(tcell.NewEventKeyEx(tcell.KeyRune, "R", tcell.ModShift, true, tcell.KeyR, 1))
	if a.compose.editor.String() != "draft R" || a.files.filePreview != nil {
		t.Fatal("viewer-only format key intercepted ordinary input")
	}
}
