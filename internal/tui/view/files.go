// Purpose: Render navigable file columns with explicit focus, selection counts and a split preview.
// Pattern: Terminal renderer.
// Usage: Session supplies sanitized names, file types, selection state and presentation positions.
// Related: internal/tui/session/render_files.go, internal/tui/view/input.go.
package view

import (
	"fmt"
	"github.com/gdamore/tcell/v3"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/tui/input"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/rivo/uniseg"
	"strings"
)

type FileEntry struct {
	Name              string
	Directory, Marked bool
}

type FileColumn struct {
	Title, Position string
	Entries         []FileEntry
	Selected, X     int
	Active, Divider bool
}
type FilesDisplay struct {
	Language     locale.Language
	Selected     int
	Find         string
	Miss         bool
	Activity     Activity
	Usage        modelapi.TokenUsage
	Columns      []FileColumn
	Path, Status string
	ColumnWidth  int
	References   []string
	Layout       ComposerLayout
	Input        input.Window
	InputFocused bool
	BrowserWidth int
	Preview      *FilePreviewDisplay
}

func Files(screen tcell.Screen, display FilesDisplay, w, h int) {
	if display.Preview != nil && display.Preview.Full {
		Header(screen, display.Path, display.Usage, w, display.Activity)
		FilePreview(screen, *display.Preview, w, h)
		return
	}
	width := display.ColumnWidth
	t := display.Language.Text
	Header(screen, t("Browse files"), display.Usage, w, display.Activity)
	subtle := tcell.StyleDefault.Dim(true)
	left := display.BrowserWidth
	badge := fmt.Sprintf(" %s %d ", t("Selected"), display.Selected)
	label := t("Project")
	if display.Path != "." && display.Path != "" {
		label = strings.ReplaceAll(display.Path, "/", " › ")
	}
	if display.Find != "" {
		label = display.Find
		if display.Miss {
			label += "  ·  " + t("No matches")
		}
	}
	if bw := uniseg.StringWidth(badge); left > bw+10 {
		left -= bw
		Text(screen, left, 1, bw, badge, usageColor(0).Reverse(display.Selected > 0))
	}
	if h > 4 {
		Text(screen, 0, 1, left, "◆ "+label, usageColor(0).Bold(true))
	}
	for _, column := range display.Columns {
		x := column.X
		focused := column.Active && !display.InputFocused && display.Preview == nil
		style := subtle
		if focused {
			style = usageColor(1).Bold(true)
		}
		room := width
		if n := len(column.Position); n > 0 && width >= n+7 {
			room -= n + 1
			Text(screen, x+width-n, 2, n, column.Position, style)
		}
		Text(screen, x, 2, room, column.Title, style)
		if len(column.Entries) == 0 && display.Layout.ReferenceY > 4 && display.Status == "" {
			Text(screen, x, 3, width, t("Empty folder"), subtle)
		}
		for i, entry := range column.Entries {
			active := focused && i == column.Selected
			prefix := "  "
			if active {
				prefix = "› "
			}
			mark := "○ "
			if entry.Marked {
				mark = "✓ "
			}
			name := entry.Name
			row := tcell.StyleDefault
			if entry.Directory {
				name += "/"
				row = usageColor(1)
			}
			if entry.Marked {
				row = usageColor(0)
			}
			if !column.Active {
				row = row.Dim(true)
			}
			if active {
				row = usageColor(0).Bold(true).Reverse(true)
			}
			Text(screen, x, 3+i, width, prefix+mark+name, row)
		}
		if column.Divider {
			for y := 2; y < display.Layout.ReferenceY-1; y++ {
				Text(screen, x+width, y, 1, "│", subtle)
			}
		}
	}
	if display.Layout.ReferenceY > 3 {
		style := subtle
		if display.InputFocused {
			style = usageColor(0).Bold(true)
		}
		Text(screen, 0, display.Layout.ReferenceY-1, display.BrowserWidth, "─ "+t("Input")+" "+strings.Repeat("─", display.BrowserWidth), style)
	}
	drawReferences(screen, display.References, display.Layout.ReferenceY, display.BrowserWidth, display.Layout.ReferenceRows)
	if display.Status != "" {
		Text(screen, 0, display.Layout.InputY-1, display.BrowserWidth, display.Status, tcell.StyleDefault)
	}
	Input(screen, display.Input, display.Layout.InputY, display.BrowserWidth)
	if display.Preview != nil {
		FilePreview(screen, *display.Preview, w, h)
	}
	if !display.InputFocused {
		screen.HideCursor()
	}
}
