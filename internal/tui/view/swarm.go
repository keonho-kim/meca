// Purpose: Own the active Swarm overview and allocate space above a compact response window.
// Pattern: Bounded presentation snapshot, refreshed only on assignment changes.
// Usage: Session receives assignment snapshots and Chat reserves and draws the visible rows.
// Related: internal/tui/session/render_chat.go, internal/commands/teamrequest/dashboard.go.
package view

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/tui/markdown"
)

// Preserve the user's terminal background and foreground. Glyphs carry the
// same state as the color even when the terminal reduces the palette.
var (
	swarmAccent  = tcell.StyleDefault.Foreground(tcell.NewHexColor(0x588ab4)).Bold(true)
	swarmSuccess = tcell.StyleDefault.Foreground(tcell.NewHexColor(0x31947d))
	swarmWarning = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xb58236))
	swarmError   = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xd36262))
	swarmMuted   = tcell.StyleDefault.Dim(true)
)

// State marks remain legible without color.
type swarmState struct {
	status, key, mark string
	style             tcell.Style
}

var swarmStates = [...]swarmState{
	{"running", "Running", "●", swarmAccent},
	{"failed", "Failed", "×", swarmError},
	{"blocked", "Swarm blocked", "!", swarmWarning},
	{"suspended", "Swarm suspended", "Ⅱ", swarmMuted},
	{"cancelled", "Swarm cancelled", "–", swarmMuted},
	{"queued", "Swarm queued", "○", swarmMuted},
	{"completed", "Completed", "✓", swarmSuccess},
}

func statusFor(row work.Assignment) swarmState {
	for _, state := range swarmStates {
		if state.status == row.Status {
			return state
		}
	}
	return swarmState{key: row.Status, mark: "·", style: swarmMuted}
}

type SwarmHUD struct {
	board                                                   swarmBoard
	rows                                                    []work.Assignment
	previews                                                [][]markdown.Span
	finished, failed, running, queued, suspended, cancelled int
}

func NewSwarmHUD(rows []work.Assignment) SwarmHUD {
	h := SwarmHUD{rows: rows, previews: make([][]markdown.Span, len(rows))}
	h.board.progress = make([][]markdown.Span, len(rows))
	for i, row := range rows {
		h.previews[i] = previewMarkdown(row.Title)
		h.board.progress[i] = previewMarkdown(row.ActivityText())
		h.board.latest = i
		h.count(row, 1)
	}
	h.board.selected = h.board.latest
	return h
}

func (h *SwarmHUD) Apply(update work.AssignmentUpdate) {
	if update.Replace && (len(h.rows) > len(update.Rows) || !slices.EqualFunc(h.rows, update.Rows[:len(h.rows)], func(old, row work.Assignment) bool { return old.ID == row.ID })) {
		focused := h.board.focused
		*h = NewSwarmHUD(update.Rows)
		h.board.focused = focused
		return
	}
	for pos, row := range update.Rows {
		i := int(row.Slot) - 1
		if update.Replace {
			i = pos
		} else if i < 0 {
			i = slices.IndexFunc(h.rows, func(item work.Assignment) bool { return item.ID == row.ID })
		}
		if i == len(h.rows) && row.Title != "" {
			h.rows = append(h.rows, row)
			h.previews = append(h.previews, previewMarkdown(row.Title))
			h.board.progress = append(h.board.progress, previewMarkdown(row.ActivityText()))
			h.board.latest = i
			h.count(row, 1)
			continue
		}
		if i < 0 || i >= len(h.rows) {
			continue
		}
		old := h.rows[i]
		if old.ID != row.ID || !update.Replace && old.Revision >= row.Revision || update.Replace && old == row {
			continue
		}
		if !update.Replace && row.Title == "" {
			row.Title = old.Title
		}
		if row.Title != old.Title {
			h.previews[i] = previewMarkdown(row.Title)
		}
		if old.Progress != row.Progress || old.Author != row.Author || old.Notify != row.Notify {
			h.board.progress[i] = previewMarkdown(row.ActivityText())
		}
		if d := h.board.detail; d != nil && d.slot == i && (row.Title != old.Title || old.ActivityText() != row.ActivityText()) {
			d.width = 0
		}
		h.count(old, -1)
		h.rows[i] = row
		h.board.latest = i
		h.count(row, 1)
	}
}

func (h *SwarmHUD) count(row work.Assignment, delta int) {
	switch row.Status {
	case "running":
		h.running += delta
	case "queued":
		h.queued += delta
	case work.Suspended:
		h.suspended += delta
		h.finished += delta
	case work.Cancelled:
		h.cancelled += delta
		h.finished += delta
	case "completed":
		h.finished += delta
	default:
		h.finished += delta
		h.failed += delta
	}
}

func activityLabel(a Activity, row work.Assignment, fallback string) string {
	label := phaseLabel(a, row, fallback)
	if row.Attempt > 1 {
		return fmt.Sprintf("↻%d %s", row.Attempt, label)
	}
	return label
}
func phaseLabel(a Activity, row work.Assignment, fallback string) string {
	switch row.Phase {
	case "quiet":
		return a.Language.Text("Swarm quiet")
	case "receiving":
		return row.Tool + " · " + a.Language.Text("Swarm model")
	case "model":
		return a.Language.Text("Swarm model")
	case "workspace":
		return a.Language.Text("Swarm workspace")
	case "capacity":
		return a.Language.Text("Swarm capacity")
	case "compacting":
		return a.Language.Text("Swarm compacting")
	case "waiting":
		return a.Language.Text("Swarm waiting")
	case "dependency":
		return a.Language.Text("Swarm dependency")
	case "memory":
		return a.Language.Text("Swarm memory")
	case "tool":
		return row.Tool
	}
	return a.Language.Text(fallback)
}

// Each list scrolls independently. The board also reserves a summary, activity
// heading, footer and up to two blank lines when the terminal has room.
const swarmWindow = 5
const boardRows = 5 + 2*swarmWindow

// Height returns unused rows to the conversation, including during inspection.
func (h SwarmHUD) Height(available int) int {
	if available < 3 {
		return 0
	}
	limit := min(available-2, max(1, (available*7+5)/10))
	if len(h.rows) == 0 {
		return min(2, limit)
	}
	if h.board.detail != nil {
		return min(limit, boardRows)
	}
	return min(limit, 5+min(swarmWindow, h.rosterCount())+min(swarmWindow, len(h.rows)))
}

func swarmInset(width int) int {
	if width >= 68 {
		return 2
	}
	return 0
}

func (h SwarmHUD) drawSummary(screen tcell.Screen, a Activity, width int) {
	x := swarmInset(width)
	total := len(h.rows)
	if total == 0 {
		key := "Swarm ready"
		if a.Running {
			key = "Assigning work"
		}
		Text(screen, x, 1, width-x, a.Language.Text(key), swarmMuted)
		return
	}
	done := h.finished - h.failed - h.suspended - h.cancelled
	label := fmt.Sprintf("%s  %d/%d", a.Language.Text("Assignments"), done, total)
	x += Text(screen, x, 1, width-x, label, tcell.StyleDefault.Bold(true))
	if width >= 68 {
		x += 2
		x += Text(screen, x, 1, width-x, strings.Repeat("■", done), swarmSuccess)
		x += Text(screen, x, 1, width-x, strings.Repeat("×", h.failed), swarmError)
		x += Text(screen, x, 1, width-x, strings.Repeat("–", h.suspended+h.cancelled)+strings.Repeat("□", total-h.finished), swarmMuted)
	}
	if a.Running && h.finished == total {
		viewLabel := a.Language.Text("Reviewing reports")
		Text(screen, x+2, 1, max(0, width-x-2), viewLabel, swarmAccent)
		return
	}
	for _, stat := range []struct {
		key   string
		n     int
		style tcell.Style
	}{
		{"Swarm suspended", h.suspended, swarmMuted}, {"Swarm cancelled", h.cancelled, swarmMuted}, {"Swarm incomplete", h.failed, swarmWarning}, {"Running", h.running, swarmAccent}, {"Swarm queued", h.queued, swarmMuted},
	} {
		if stat.n > 0 && x+2 < width {
			x += 2
			x += Text(screen, x, 1, width-x, fmt.Sprintf("%s %d", a.Language.Text(stat.key), stat.n), stat.style)
		}
	}
}

func (h SwarmHUD) rosterCount() int {
	done := h.finished - h.failed - h.suspended - h.cancelled
	n := len(h.rows)
	if h.board.roster > 0 {
		return n
	}
	if done > 0 {
		n++
		if !h.board.showDone {
			n -= done
		}
	}
	return n
}

func (h *SwarmHUD) drawRoster(screen tcell.Screen, width, y, count int, a Activity) int {
	b := &h.board
	b.rosterEnd = y + count
	b.rosterOverflow = max(0, h.rosterCount()-count)
	b.rosterOffset = min(b.rosterOffset, b.rosterOverflow)
	if selected := b.roster; selected > 0 {
		// Keep the keyboard order stable while statuses change.
		first := max(0, selected-count)
		for i := first; i < first+count; i++ {
			row := h.rows[i]
			h.drawSwarmRow(screen, a, y, width, boardEntry{slot: i, at: row.Time, row: row}, true, i+1 == selected)
			y++
		}
		return y
	}
	done := h.finished - h.failed - h.suspended - h.cancelled
	if done > 0 && count > 0 {
		mark := "▸"
		if h.board.showDone {
			mark = "▾"
		}
		x := swarmInset(width)
		Text(screen, x, y, width-x, fmt.Sprintf("%s %s  %d", mark, a.Language.Text("Completed"), done), swarmSuccess)
		h.board.targets[y] = toggleDone
		y++
		count--
	}
	skip := b.rosterOffset
	for i, row := range h.rows {
		if row.Status == "completed" && !h.board.showDone {
			continue
		}
		if count == 0 {
			break
		}
		if skip > 0 {
			skip--
			continue
		}
		h.drawSwarmRow(screen, a, y, width, boardEntry{slot: i, at: row.Time, row: row}, true, false)
		y++
		count--
	}
	return y
}
