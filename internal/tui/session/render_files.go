// Purpose: Project browser positions, selected references and sanitized file entries into a snapshot.
// Pattern: Presentation projection.
// Usage: Session supplies view.Files without transferring browser state.
// Related: internal/tui/browser/browser.go, internal/tui/view/files.go.
package session

import (
	"fmt"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/tui/view"
)

func (a *app) renderFiles(w, h int) {
	display := view.FilesDisplay{Activity: a.activity(), Usage: a.chat.displayTokens(), ColumnWidth: a.opts.Config.UI.ColumnWidth, Status: a.status}
	if a.files.directoryLoading {
		display.Status = a.language.Text("Reading directory…")
	}
	if a.files.fileSendConfirm {
		prompt, _ := a.fileInputAction()
		display.Status = a.language.Text(prompt)
	}
	display.BrowserWidth = w
	display.Language = a.language
	display.Selected = len(a.files.browser.Selected)
	if a.files.find != "" {
		display.Find = a.files.find
		display.Miss = !a.files.matchesCurrent()
	}
	if column := a.files.browser.Current(); column != nil {
		display.Path = a.opts.Vault.Redact(column.Path)
	}
	a.headerTitle = a.language.Text("Browse files")
	if p := a.files.filePreview; p != nil {
		x := 0
		if !p.Full {
			display.BrowserWidth = max(1, w/2)
			x = display.BrowserWidth + 1
		}
		offset := 0
		a.ensurePreviewLayout(max(1, w-x))
		if !p.Loading && !p.NeedsLayout(max(1, w-x)) {
			p.Offset = min(p.Offset, max(0, p.Count(max(1, w-x))-max(1, h-2)))
			offset = p.Offset
		}
		mode := ""
		if p.IsMarkdown() {
			mode = a.language.Text("Rendered")
			if p.Raw {
				mode = a.language.Text("Raw")
			}
		}
		display.Preview = &view.FilePreviewDisplay{Path: p.Path, Mode: mode, Rows: p.Window(max(1, w-x), offset, max(1, h-2), a.language), Full: p.Full, X: x}
		display.ColumnWidth = min(display.ColumnWidth, max(1, display.BrowserWidth-1))
		if p.Full {
			a.headerTitle = display.Path
			view.Files(a.screen, display, w, h)
			return
		}
	}
	display.Input = a.composerWindow(display.BrowserWidth, min(a.opts.Config.UI.InputMaxLines, max(1, h-4)))
	display.References = a.selectedReferenceLines(display.BrowserWidth, h-len(display.Input.Rows)-4)
	display.Layout = view.Composer(len(display.Input.Rows), h, view.Completions{}, display.Status, len(display.References))
	display.InputFocused = a.files.browser.Input && !a.files.fileSendConfirm
	entryRows := max(0, display.Layout.ReferenceY-4)
	visible := max(1, display.BrowserWidth/(display.ColumnWidth+1))
	start := max(0, a.files.browser.Active-visible+1)
	count := min(visible, len(a.files.browser.Columns)-start)
	if count > 0 {
		display.ColumnWidth = max(1, display.BrowserWidth/count-1)
		display.Columns = make([]view.FileColumn, 0, count)
	}
	for i := start; i < min(len(a.files.browser.Columns), start+visible); i++ {
		column := a.files.browser.Columns[i]
		offset := max(0, column.Index-entryRows+1)
		value := view.FileColumn{Title: a.opts.Vault.Redact(filepath.Base(filepath.Clean(column.Path)) + "/"), Selected: column.Index - offset, X: (i - start) * (display.ColumnWidth + 1), Active: i == a.files.browser.Active, Divider: i < start+count-1}
		if column.Path == "." {
			value.Title = a.language.Text("Project")
		}
		if len(column.Entries) > 0 {
			value.Position = fmt.Sprintf("%d/%d", column.Index+1+column.Offset, len(column.Entries)+column.Offset)
			if column.More {
				value.Position += "+"
			}
		}
		end := min(len(column.Entries), offset+entryRows)
		value.Entries = make([]view.FileEntry, 0, max(0, end-offset))
		for index := offset; index < end; index++ {
			entry := column.Entries[index]
			marked := false
			if display.Selected != 0 {
				path := filepath.Join(column.Path, entry.Name)
				if entry.Directory {
					path += "/"
				}
				marked = a.files.browser.Selected[path]
			}
			value.Entries = append(value.Entries, view.FileEntry{Name: a.opts.Vault.Redact(entry.Name), Directory: entry.Directory, Marked: marked})
		}
		display.Columns = append(display.Columns, value)
	}
	if a.files.filePreview == nil && !a.files.fileSendConfirm {
		a.inputRegion = inputRegion{editor: &a.compose.editor, window: display.Input, y: display.Layout.InputY, width: display.BrowserWidth, revision: a.compose.editor.Revision()}
	}
	view.Files(a.screen, display, w, h)
}
