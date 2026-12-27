// Purpose: Reserve the measured footer consistently for rendering, scrolling and selection.
// Pattern: Presentation layout projection.
// Usage: Render takes one footer snapshot; event handlers query bodyHeight for the same geometry.
// Related: internal/tui/session/render.go, internal/tui/session/keymap.go, internal/tui/view/footer.go.
package session

import "github.com/keonho-kim/meca/internal/tui/view"

func (a *app) footerLayout(width, height int) (int, view.FooterLayout) {
	keys := a.shortcuts()
	if a.textSelection.Dragging() && a.footerRows > 0 {
		// Keep mouse coordinates stable until the drag finishes.
		rows := min(a.footerRows, max(1, height-2))
		return max(0, height-rows), view.LayoutFooter(keys, width, rows+2)
	}
	footer := view.LayoutFooter(keys, width, height)
	body := max(0, height-footer.Rows())
	if a.focus() == focusModel {
		// The hint row count changes while typing and looking up models.
		// Keep provider wrapping and editor coordinates stable across those changes.
		body = min(body, max(4, height-1-view.MaxKeymapRows))
	}
	return body, footer
}

func (a *app) bodyHeight(height int) int {
	width, _ := a.screen.Size()
	body, _ := a.footerLayout(width, height)
	return body
}
