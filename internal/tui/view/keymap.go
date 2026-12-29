// Purpose: Measure keyboard hints once and share their bounded row placement with drawing.
// Pattern: Immutable per-frame presentation plan.
// Usage: Session and startup create a KeymapLayout and use its Rows and Draw methods.
// Related: internal/tui/session/keymap.go, internal/tui/startup/resume.go, internal/tui/view/cells.go.
package view

import (
	"slices"

	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"
)

type Shortcut struct{ Key, Label string }

type keymapHint struct {
	Shortcut
	keyWidth, width, rank int
}

type KeymapLayout struct {
	rows  [][]keymapHint
	width int
}

// MaxKeymapRows applies to both session screens and the conversation picker.
const MaxKeymapRows = 2

// Prefer the actions at the current focus. Global exit remains available
// without crowding out the main action on narrow terminals.
var primaryKeys = []string{"Enter", "Esc/Enter", "Enter/→", "Y", "Esc", "Esc/←", "Shift+N", "Tab", "Tab/→", "Tab/←", "Shift+Tab", "Tab/Shift+Tab", "F2", "F3", "End", "↑/↓", "←/→", "←", "→", "Space", "Ctrl+C", "Ctrl+Shift+C", "Shift+R", "Ctrl+Backspace", "Shift+↑/↓/←/→", "Shift+↑/←", "!", "$", "@", "/", ":q"}
var supportingKeys = []string{"Backspace/Delete", "Ctrl+U", "Shift+Enter", "Ctrl+↑/↓", "Opt+↑/↓", "Ctrl+G", "Ctrl+O", "PgUp/PgDn", "PgUp", "PgDn", "Home/End"}

func LayoutKeymap(shortcuts []Shortcut, width, maxRows int) KeymapLayout {
	return KeymapLayout{rows: keymapLines(shortcuts, width, maxRows), width: width}
}

func (l KeymapLayout) Rows() int { return len(l.rows) }

func (l KeymapLayout) Draw(screen tcell.Screen, y int) {
	for row, shortcuts := range l.rows {
		drawShortcuts(screen, shortcuts, 0, y+row, l.width)
	}
}

func drawShortcuts(screen tcell.Screen, shortcuts []keymapHint, x, y, end int) {
	for _, shortcut := range shortcuts {
		Text(screen, x, y, end-x, shortcut.Key, panelColor(1).Bold(true))
		labelX := x + shortcut.keyWidth + 1
		if labelX < end {
			Text(screen, labelX, y, end-labelX, shortcut.Label, tcell.StyleDefault.Dim(true))
		}
		x += shortcut.width + 2
	}
}

func keymapLines(shortcuts []Shortcut, width, maxRows int) [][]keymapHint {
	if width < 1 || maxRows < 1 || len(shortcuts) == 0 {
		return nil
	}
	maxRows = min(maxRows, MaxKeymapRows)
	ordered := measureShortcuts(shortcuts)
	needed := -2
	for _, shortcut := range ordered {
		needed += shortcut.width + 2
	}
	separate := maxRows > 1 && needed > width
	rows := packShortcuts(ordered, width, maxRows, separate)
	if separate && shortcutCount(rows) < len(shortcuts) {
		packed := packShortcuts(ordered, width, maxRows, false)
		if shortcutCount(packed) > shortcutCount(rows) {
			rows = packed
		}
	}
	if len(rows[0]) == 0 {
		return nil
	}
	if shortcutCount(rows) < len(shortcuts) {
		last := len(rows) - 1
		used := 0
		for _, shortcut := range rows[last] {
			used += shortcut.width + 2
		}
		if used+1 <= width {
			rows[last] = append(rows[last], keymapHint{Shortcut: Shortcut{Key: "…"}, keyWidth: 1, width: 1})
		}
	}
	return rows
}

func shortcutCount(rows [][]keymapHint) int {
	count := 0
	for _, row := range rows {
		count += len(row)
	}
	return count
}

// Keep priority order, using spare first-row space when separating groups
// would hide controls that can fit within the same two-row budget.
func packShortcuts(ordered []keymapHint, width, maxRows int, separate bool) [][]keymapHint {
	rows := [][]keymapHint{{}}
	cells := 0
	for _, shortcut := range ordered {
		count := shortcut.width
		if count > width {
			continue
		}
		supporting := shortcut.rank >= len(primaryKeys) && shortcut.rank < len(primaryKeys)+len(supportingKeys)
		if cells > 0 && (cells+count > width || separate && len(rows) == 1 && supporting) {
			if len(rows) == maxRows {
				continue
			}
			rows = append(rows, []keymapHint{})
			cells = 0
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], shortcut)
		cells += count + 2
	}
	return rows
}

func shortcutRank(key string) int {
	if n := slices.Index(primaryKeys, key); n >= 0 {
		return n
	}
	if n := slices.Index(supportingKeys, key); n >= 0 {
		return len(primaryKeys) + n
	}
	return len(primaryKeys) + len(supportingKeys)
}

func measureShortcuts(shortcuts []Shortcut) []keymapHint {
	ordered := make([]keymapHint, len(shortcuts))
	for i, shortcut := range shortcuts {
		keyWidth := uniseg.StringWidth(shortcut.Key)
		ordered[i] = keymapHint{Shortcut: shortcut, keyWidth: keyWidth, width: keyWidth + 1 + uniseg.StringWidth(shortcut.Label), rank: shortcutRank(shortcut.Key)}
	}
	slices.SortStableFunc(ordered, func(a, b keymapHint) int { return a.rank - b.rank })
	return ordered
}
