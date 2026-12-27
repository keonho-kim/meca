// Purpose: Verify file navigation, previews and inline Markdown references.
// Pattern: Terminal workflow tests.
// Usage: go test ./internal/tui/session -run TestFilePreview.
// Related: internal/tui/session/file_preview.go, internal/tui/session/files.go.
package session

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/fileview"
	"github.com/keonho-kim/meca/internal/tui/preview"
)

func TestFilePreviewModesAndFolderNavigation(t *testing.T) {
	a := fixture(t)
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	a.ctx = ctx
	defer func() { cancel(); a.shutdown() }()
	root := a.opts.Session.ProjectRoot
	if err := os.Mkdir(filepath.Join(root, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello\nworld\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.openFiles(".")
	finishBrowserIO(t, a)
	a.status = ""
	renderPreview(t, a)
	if !strings.Contains(screenLine(a.screen, 3, 80), "○ sub/") || !strings.Contains(screenLine(a.screen, 4, 80), "○ a.txt") {
		t.Fatal("file types not visible")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	finishBrowserIO(t, a)
	if a.files.filePreview != nil || a.files.browser.Active != 1 {
		t.Fatal("Enter did not open the folder")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyLeft, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyDown, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, " ", 0))
	finishBrowserIO(t, a)
	renderPreview(t, a)
	if !strings.Contains(screenLine(a.screen, 4, 80), "✓ a.txt") {
		t.Fatal("selection checkbox missing")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyTab, "", 0))
	for a.files.filePreview != nil && a.files.filePreview.Loading {
		select {
		case n := <-a.events:
			a.receive(n)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if a.files.filePreview == nil || a.files.filePreview.Full {
		t.Fatal("Tab did not open half preview")
	}
	renderPreview(t, a)
	if !strings.Contains(screenLine(a.screen, 2, 80)[40:], "1 | hello") {
		t.Fatal("preview not in right half")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	renderPreview(t, a)
	if !a.files.filePreview.Full || !strings.Contains(screenLine(a.screen, 2, 80), "1 | hello") {
		t.Fatal("Enter did not expand preview")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if a.files.filePreview != nil || a.page != "files" || a.files.browser.Current().Index != 1 {
		t.Fatal("Esc did not restore browser")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	if a.files.filePreview == nil || !a.files.filePreview.Full {
		t.Fatal("Enter did not open fullscreen directly")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))

}

func TestFilePreviewEscapeLeavesAgentRunning(t *testing.T) {
	a := fixture(t)
	a.files.previewRevision = 4
	a.page = "files"
	a.files.filePreview = &preview.State{Content: "hello", Full: true}
	a.work.state = workerAgent
	cancelled := false
	a.work.cancel = func() { cancelled = true }
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if a.files.filePreview != nil || cancelled || !a.work.state.active() {
		t.Fatal("preview Esc interrupted agent")
	}
	a.receive(notice{PreviewRevision: a.files.previewRevision - 1, FilePreview: &fileview.Preview{Content: "stale"}})
	if a.files.filePreview != nil {
		t.Fatal("stale read reopened preview")
	}
}

func TestInlinePathsInsertWithoutSending(t *testing.T) {
	a := fixture(t)
	root := a.opts.Session.ProjectRoot
	if err := os.Mkdir(filepath.Join(root, "guide"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "guide", "read me.md"), []byte("private body"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Readme.md"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "read-elsewhere"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ query, link string }{{"@read", "[guide/read me.md](guide/read%20me.md)"}, {"@guide/", "[guide/](guide/)"}} {
		a.compose.editor.Set("See later")
		a.compose.editor.MoveTo(4)
		typeInput(a, tc.query)
		for a.skills.hintBusy {
			a.workers.Wait()
			select {
			case n := <-a.events:
				a.receive(n)
			default:
				t.Fatal("missing completion")
			}
		}
		if !a.compose.commandOpen || len(a.compose.paths) == 0 || tc.query == "@read" && len(a.compose.paths) != 1 {
			t.Fatal(a.status, a.compose.paths)
		}
		a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
		if got := a.compose.editor.String(); got != "See "+tc.link+" later" || a.work.state.active() {
			t.Fatal(got)
		}
	}
}
