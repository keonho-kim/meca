// Purpose: Display the selected parent objective with the terminal Markdown renderer.
// Pattern: One width-keyed layout released on collapse or a new batch.
// Usage: Visible board rows supply mouse targets. F3 and Enter inspect the highlighted activity.
// Related: internal/tui/view/swarm_board.go, internal/tui/markdown/render.go, internal/tui/session/mouse.go.
package view

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/tui/markdown"
)

const (
	toggleDone  = -1
	closeDetail = -2
)

type boardDetail struct {
	slot, width, scroll, page int
	lines                     []markdown.Line
}

func childMode(mode string) string {
	if mode == "team" {
		return "Team"
	}
	return "Single"
}

func previewMarkdown(source string) []markdown.Span {
	if source == "" {
		return nil
	}
	// Bound only the single-row preview. The expanded reader uses the original.
	if len(source) > 1024 {
		end := 1024
		for !utf8.RuneStart(source[end]) {
			end--
		}
		source = source[:end]
	}
	first, _, _ := strings.Cut(strings.TrimSpace(source), "\n")
	// Only the first line is shown. Parse once, independent of the live viewport width.
	text := strings.ReplaceAll(markdown.SafeText(first), "\t", " ")
	if lines := markdown.Render(text, max(1, len(text)*2)); len(lines) > 0 && len(lines[0].Spans) > 0 {
		return lines[0].Spans
	}
	return []markdown.Span{{Text: text}}
}

func (h *SwarmHUD) expand(slot int) {
	h.board.focused = true
	h.board.paused = true
	h.board.detail = &boardDetail{slot: slot}
}

func (h *SwarmHUD) ClickRow(y int) bool {
	if y <= 0 || y >= len(h.board.targets) {
		return false
	}
	target := h.board.targets[y]
	switch target {
	case 0:
		return false
	case toggleDone:
		h.board.showDone = !h.board.showDone
		h.board.rosterOffset = 0
	case closeDetail:
		h.board.detail = nil
	default:
		b := &h.board
		if b.activityStart > 0 && y >= b.activityStart {
			b.selected = target - 1
			b.roster = 0
		}
		h.expand(target - 1)
	}
	return true
}

func (h *SwarmHUD) Wheel(y, delta int) {
	b := &h.board
	switch {
	case b.detail != nil:
		b.detail.move(delta)
	case y >= 2 && y < b.rosterEnd:
		if b.roster > 0 {
			h.moveSelection(delta)
		} else {
			b.rosterOffset = max(0, min(b.rosterOverflow, b.rosterOffset+delta))
		}
	default:
		b.moveActivity(delta)
	}
}

func (d *boardDetail) move(delta int) {
	d.scroll = max(0, min(d.scroll+delta, len(d.lines)-d.page))
}

func (h *SwarmHUD) detailKey(key tcell.Key) bool {
	d := h.board.detail
	switch key {
	case tcell.KeyEscape, tcell.KeyEnter:
		h.board.detail = nil
	case tcell.KeyUp:
		d.move(-1)
	case tcell.KeyDown:
		d.move(1)
	case tcell.KeyPgUp:
		d.move(-d.page)
	case tcell.KeyPgDn:
		d.move(d.page)
	case tcell.KeyHome:
		d.scroll = 0
	case tcell.KeyEnd:
		d.move(len(d.lines))
	}
	return true
}

func (h *SwarmHUD) drawDetail(screen tcell.Screen, width, height int, a Activity) {
	d := h.board.detail
	job := h.rows[d.slot]
	if d.width != width {
		d.width = width
		d.lines = nil
		for _, line := range markdown.Render(markdown.SafeText(job.Title+"\n\n"+job.ActivityText()), width-2) {
			for part := range line.RowsFrom(width-2, 0, "") {
				d.lines = append(d.lines, part)
			}
		}
	}
	d.page = max(0, height-3)
	d.move(0)
	end := min(len(d.lines), d.scroll+d.page)
	label := fmt.Sprintf("▾ %s  #%s · %s  %d/%d", a.Language.Text("Swarm collapse"), taskNumber(job, d.slot), childMode(job.Mode), end, len(d.lines))
	if job.SourceTask > 0 {
		label += fmt.Sprintf(" ← #%d", job.SourceTask)
	}
	if job.Phase != "" || job.Attempt > 1 {
		label += " · " + activityLabel(a, job, statusFor(job).key)
	}
	section(screen, 2, width, label, swarmAccent)
	h.board.targets[2] = closeDetail
	for i, line := range d.lines[d.scroll:end] {
		styledText(screen, 2, 3+i, width-2, line.Spans, tcell.StyleDefault)
	}
}
