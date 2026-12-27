// Purpose: Project focused menus and keep header-only refreshes aligned.
// Pattern: Windowed presentation adapter.
// Usage: Session rendering delegates to skills, MCP or the exit confirmation.
// Related: internal/tui/session/menu_keys.go, internal/tui/view/menu.go.
package session

import "github.com/keonho-kim/meca/internal/tui/view"

func (a *app) menuDisplay(title string) view.MenuDisplay {
	a.headerTitle = title
	return view.MenuDisplay{Activity: a.activity(), Usage: a.chat.displayTokens(), Title: title, Selected: a.choice, Total: len(a.choices), Status: a.status, Command: a.menuInput.String()}
}

func (a *app) renderMenu(w, h int) {
	switch a.page {
	case "mcp":
		a.renderMCP(w, h)
	case "skills":
		a.renderSkills(w, h)
	default:
		d := a.menuDisplay(a.language.Text(a.page))
		d.Offset = max(0, a.choice-view.MenuRows(h)+1)
		for _, label := range a.choices[d.Offset:min(len(a.choices), d.Offset+view.MenuRows(h))] {
			d.Rows = append(d.Rows, view.MenuRow{Label: a.language.Text(label)})
		}
		view.Menu(a.screen, d, w, h)
	}
}

func (a *app) menuPageSize() int {
	_, h := a.screen.Size()
	return view.MenuRows(h - a.footerRows)
}
