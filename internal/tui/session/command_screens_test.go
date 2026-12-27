// Purpose: Verify settings commands stage changes and file navigation closes without stopping active work.
// Pattern: Virtual terminal command contract tests.
// Usage: go test ./internal/tui/session -run 'TestLanguagePicker|TestFileScreen'.
// Related: internal/tui/session/language.go, internal/tui/session/files.go, internal/tui/session/keys.go.
package session

import (
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/fileview"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/keonho-kim/meca/internal/tui/preview"
)

func TestLanguagePickerProtectsActiveWork(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.work.state = workerAgent
	a.showConfig()
	a.configKey(tcell.KeyTab)
	a.configKey(tcell.KeyDown)
	a.configKey(tcell.KeyEnter)
	if a.work.state != workerAgent || a.configPanel.saving || a.configPanel.message == "" || a.opts.Config.Language != config.LanguageAuto {
		t.Fatal("language save interfered with current work")
	}
	a.configKey(tcell.KeyLeft)
	a.configKey(tcell.KeyEscape)
	if a.configPanel != nil || a.work.state != workerAgent {
		t.Fatal("closing settings cancelled the active task")
	}
}

func TestFileScreenEscClosesForegroundBeforeActiveTask(t *testing.T) {
	a := screenFixture(t)
	a.page = "files"
	a.files.browser.Open(".", []fileview.Entry{{Name: "README.md"}}, false)
	a.files.browser.Input = true
	a.files.browser.Selected = map[string]bool{"README.md": true}
	a.compose.editor.Set("keep draft")
	a.files.filePreview = &preview.State{Full: true}
	a.work.state = workerAgent
	cancelled := false
	a.work.cancel = func() { cancelled = true }
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if a.files.filePreview != nil || a.page != "files" || !a.files.browser.Input || cancelled {
		t.Fatal("Esc did not close only the file preview")
	}
	if label := keymapLabels(t, a)["Esc"]; label != "닫기" {
		t.Fatalf("input Escape hint=%q", label)
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if a.page != "chat" || cancelled || a.compose.editor.String() != "keep draft" || !a.files.browser.Selected["README.md"] {
		t.Fatal("closing file browser cancelled active work or lost the draft")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if !cancelled {
		t.Fatal("chat Escape no longer stops the active task")
	}
}

func TestFileScreenEscCancelsLookupAndCloses(t *testing.T) {
	a := screenFixture(t)
	a.page, a.files.directoryLoading = "files", true
	cancelled := false
	a.files.reads.Directory.Begin(0, func() { cancelled = true })
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if !cancelled || a.files.directoryLoading || a.page != "chat" {
		t.Fatal("Esc did not cancel lookup and return to chat in one step")
	}
}
