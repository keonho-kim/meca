// Purpose: Inspect the latest activity per assignment without changing the chat draft.
// Pattern: Event-loop-owned selection over immutable assignment snapshots.
// Usage: Swarm keeps the board above chat. F3 moves keyboard focus between activity and the draft.
// Related: internal/tui/view/swarm.go, internal/tui/session/render.go, internal/tui/session/keys.go.
package view

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/tui/markdown"
	"github.com/keonho-kim/meca/internal/tui/textlayout"
)

type boardEntry struct {
	slot int
	at   string
	row  work.Assignment
}

type swarmBoard struct {
	progress                                            [][]markdown.Span
	focused                                             bool
	showDone                                            bool
	targets                                             []int
	activityStart, firstEntry, activityRows, rosterRows int
	rosterOffset, rosterOverflow, rosterEnd             int
	roster                                              int // One-based assignment selected with Tab. Zero selects the activity list.
	detail                                              *boardDetail
	lastFollow                                          time.Duration
	selected, latest                                    int
	paused                                              bool
}

// A slot is a viewport position. Commands always address the saved task.
func taskNumber(row work.Assignment, slot int) string {
	if id, ok := strings.CutPrefix(row.ID, "task/"); ok && id != "" {
		return id
	}
	return strconv.Itoa(slot + 1)
}

func (h *SwarmHUD) Sync(rows []work.Assignment) {
	h.Apply(work.AssignmentUpdate{Replace: true, Rows: rows})
}

func (h SwarmHUD) BoardFocused() bool   { return !h.hidden && h.board.focused }
func (h SwarmHUD) HasAssignments() bool { return len(h.rows) > 0 }

// moveSelection keeps the current focus when scrolling with the pointer.
func (h *SwarmHUD) moveSelection(delta int) {
	if h.board.roster > 0 {
		h.board.roster = max(1, min(h.board.roster+delta, len(h.rows)))
		return
	}
	h.board.moveActivity(delta)
}

func (b *swarmBoard) moveActivity(delta int) {
	b.paused = true
	b.selected = max(0, min(b.selected+delta, len(b.progress)-1))
}

func (h *SwarmHUD) BoardKey(key tcell.Key) bool {
	b := &h.board
	if key == tcell.KeyF3 && len(h.rows) > 0 {
		h.hidden = false
		b.focused = !b.focused
		return true
	}
	if !b.focused {
		return false
	}
	if b.detail != nil {
		return h.detailKey(key)
	}
	switch key {
	case tcell.KeyEscape:
		b.focused = false
		b.roster = 0
	case tcell.KeyTab, tcell.KeyBacktab:
		if b.roster == 0 {
			b.roster = 1
		} else {
			b.roster = 0
		}
	case tcell.KeyEnter:
		if b.roster > 0 {
			h.expand(b.roster - 1)
		} else if len(h.rows) > 0 {
			h.expand(b.selected)
		}
	case tcell.KeyUp:
		h.moveSelection(-1)
	case tcell.KeyDown:
		h.moveSelection(1)
	case tcell.KeyPgUp:
		h.moveSelection(-b.pageSize())
	case tcell.KeyPgDn:
		h.moveSelection(b.pageSize())
	case tcell.KeyHome:
		h.moveSelection(-len(h.rows))
	case tcell.KeyEnd:
		if b.roster > 0 {
			b.roster = len(h.rows)
		} else {
			b.paused = false
			b.selected = b.latest
		}
	}
	return true
}

// Draw only visible columns. On smaller terminals omit the time before
// shrinking the status column. Text handles wide glyphs and combining marks.
func (h *SwarmHUD) drawSwarmRow(screen tcell.Screen, a Activity, y, width int, item boardEntry, roster, selected bool) {
	h.board.targets[y] = item.slot + 1
	row := item.row
	state := statusFor(row)
	x := swarmInset(width)
	width -= x
	field := func(cells int, value string, style tcell.Style) {
		if x < width {
			Text(screen, x, y, min(cells, width-x), value, style)
		}
		x += cells + 1
	}
	if selected {
		field(1, "▸", swarmAccent)
	} else if roster {
		x += 2 // Reserve the selection marker without repeating the activity state.
	} else {
		field(1, state.mark, state.style)
	}
	if width >= 54 {
		field(8, item.at, swarmMuted)
	}
	id := "#" + taskNumber(row, item.slot)
	field(max(3, len(id)), id, tcell.StyleDefault.Bold(true))
	var body []markdown.Span
	if roster {
		if width >= 34 {
			field(6, childMode(row.Mode), tcell.StyleDefault)
		}
		if row.SourceTask > 0 && width-x >= 10 {
			width -= 6
			Text(screen, width+1, y, 5, fmt.Sprintf("←#%d", row.SourceTask), swarmMuted)
		}
		if h.previews[item.slot] == nil {
			h.previews[item.slot] = previewMarkdown(row.Title)
		}
		body = h.previews[item.slot]
	} else {
		if h.board.progress[item.slot] == nil && (row.Progress != "" || row.Author != "") {
			h.board.progress[item.slot] = previewMarkdown(row.ActivityText())
		}
		body = h.board.progress[item.slot]
		// Only the terminal size determines where progress starts.
		cells := min(width-x, max(9, width/6), 14)
		if cells <= 0 {
			return
		}
		label := a.Language.Text(state.key)
		if textlayout.Width(label) > cells {
			Text(screen, x, y, cells-1, label, state.style)
			Text(screen, x+cells-1, y, 1, "…", state.style)
			x += cells + 1
		} else {
			field(cells, label, state.style)
		}
	}
	if x < width {
		styledText(screen, x, y, width-x, body, tcell.StyleDefault)
	}
}

func section(screen tcell.Screen, y, width int, title string, style tcell.Style) {
	x := swarmInset(width)
	width -= x
	x += Text(screen, x, y, width-x, title+" ", style)
	if x < width {
		screen.FillArea(x, y, width-x, 1, '─', swarmMuted)
	}
}

func (h *SwarmHUD) draw(screen tcell.Screen, width int, layout ComposerLayout, a Activity) {
	height := layout.SwarmRows
	if height == 0 {
		return
	}
	b := &h.board
	b.activityStart, b.rosterEnd = 0, 0
	// Keep a clear line between the board footer and the parent's first line.
	if height >= 7 {
		height--
	}
	if cap(b.targets) < height+1 {
		b.targets = make([]int, height+1)
	} else {
		b.targets = b.targets[:height+1]
		clear(b.targets)
	}
	lang := a.Language.Text
	h.drawSummary(screen, a, width)
	if height < 2 {
		return
	}
	section(screen, height, width, "MECA", swarmMuted)
	if len(h.rows) == 0 || height < 3 {
		return
	}
	if b.detail != nil {
		h.drawDetail(screen, width, height, a)
		return
	}
	// Use the existing activity clock so rapid updates cannot bounce the list on every frame.
	if !b.paused && (!a.Running || b.lastFollow == 0 || a.Elapsed-b.lastFollow >= 250*time.Millisecond) {
		b.selected = b.latest
		b.lastFollow = a.Elapsed
	}
	selected := b.selected
	rosterRows := min(h.rosterCount(), max(1, (height-3)/2))
	if b.roster == 0 && b.focused && height < rosterRows+5 {
		rosterRows = 0
	}

	b.rosterRows = rosterRows
	y := h.drawRoster(screen, width, 2, rosterRows, a)
	if y >= height {
		return
	}
	if height-y >= len(h.rows)+2 {
		y++
	}
	if height-y >= 2 {
		title := fmt.Sprintf("%s  %d/%d", lang("Activity"), selected+1, len(h.rows))
		if !b.paused && width >= 36 {
			title += " · " + lang("Follow")
		}
		style := tcell.StyleDefault.Bold(true)
		if b.focused && b.roster == 0 {
			style = swarmAccent
		}
		section(screen, y, width, title, style)
		y++
	}
	visible := min(len(h.rows), height-y)
	b.activityRows = visible
	first := max(0, selected-visible+1)
	if !b.paused && selected >= b.firstEntry && selected < b.firstEntry+visible {
		first = b.firstEntry
	}
	first = min(first, max(0, len(h.rows)-visible))
	end := min(len(h.rows), first+visible)
	b.activityStart, b.firstEntry = y, first
	for i := first; i < end; i++ {
		row := h.rows[i]
		at := row.Updated
		if at == "" {
			at = row.Time
		}
		h.drawSwarmRow(screen, a, y, width, boardEntry{slot: i, at: at, row: row}, false, b.roster == 0 && i == selected)
		y++
	}
}

func (h SwarmHUD) BoardShortcuts() []Shortcut {
	keys := []Shortcut{{Key: "F3", Label: "Input"}, h.VisibilityShortcut(), {Key: "↑/↓", Label: "Scroll"}, {Key: "PgUp/PgDn", Label: "Page"}, {Key: "Ctrl+C", Label: "Exit"}}
	if h.board.detail != nil {
		return append(keys, Shortcut{Key: "Esc/Enter", Label: "Swarm collapse"}, Shortcut{Key: "Home/End", Label: "Start/end"})
	}
	keys = append(keys, Shortcut{Key: "Esc", Label: "Input"}, Shortcut{Key: "Enter", Label: "Open"})
	if h.board.roster > 0 {
		return append(keys, Shortcut{Key: "Tab", Label: "Activity"}, Shortcut{Key: "Home/End", Label: "Start/end"})
	}
	return append(keys, Shortcut{Key: "Tab", Label: "Assignments"}, Shortcut{Key: "End", Label: "Follow"})
}
