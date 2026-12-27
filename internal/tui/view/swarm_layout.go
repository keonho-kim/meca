// Purpose: Divide available terminal rows between assignments, activity and the parent.
// Pattern: View-local visibility and adaptive layout.
// Usage: Chat measures before drawing. Hiding leaves the assignment snapshot intact.
// Related: internal/tui/view/swarm_board.go, internal/tui/session/keys.go.
package view

func (h *SwarmHUD) Visible() bool { return !h.hidden }
func (h *SwarmHUD) ToggleVisibility() {
	h.hidden = !h.hidden
	h.board.focused = false
}
func (h *SwarmHUD) VisibilityShortcut() Shortcut {
	label := "Hide board"
	if h.hidden {
		label = "Show board"
	}
	return Shortcut{Key: "F2", Label: label}
}

// Keep about a fifth of the transcript for the parent. Small boards hand all
// spare lines back to chat, while inspection can use the full board budget.
func (h SwarmHUD) Height(available int) int {
	if h.hidden || available < 3 {
		return 0
	}
	limit := min(available-2, (available*4+2)/5)
	if len(h.rows) == 0 {
		return min(2, limit)
	}
	if h.board.detail != nil {
		return limit
	}
	return min(limit, 5+h.rosterCount()+len(h.rows))
}
func (b *swarmBoard) pageSize() int {
	if b.roster > 0 {
		return max(1, b.rosterRows)
	}
	return max(1, b.activityRows)
}
