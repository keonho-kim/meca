// Purpose: Jump to the next name on the current directory page without changing the chat draft.
// Pattern: Event-loop incremental search over the existing browser entries.
// Usage: Slash starts a search, arrows cycle matches, Escape leaves search.
// Related: internal/tui/session/files.go, internal/tui/session/keys.go.
package session

import (
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
)

func (f *fileBrowserState) matchesCurrent() bool {
	c := f.browser.Current()
	return c != nil && len(c.Entries) > 0 && strings.Contains(c.Entries[c.Index].Name, strings.TrimPrefix(f.find, "/"))
}

func (a *app) findFileKey(e *tcell.EventKey) bool {
	f := &a.files
	c := f.browser.Current()
	if f.find == "" {
		if e.Key() != tcell.KeyRune || e.Str() != "/" || c == nil || len(c.Entries) == 0 {
			return false
		}
		f.find = "/"
		return true
	}
	if c == nil || len(c.Entries) == 0 {
		f.find = ""
		return false
	}
	step, start := 1, 0
	switch e.Key() {
	case tcell.KeyDown:
		start = 1
	case tcell.KeyUp:
		step, start = -1, 1
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		_, n := utf8.DecodeLastRuneInString(f.find)
		f.find = f.find[:len(f.find)-n]
	case tcell.KeyCtrlU:
		f.find = "/"
	case tcell.KeyRune:
		if e.Str() == " " && f.matchesCurrent() {
			f.find = ""
			return false
		}
		if len(f.find) < 1024 {
			f.find += e.Str()
		}
	case tcell.KeyEnter, tcell.KeyRight:
		if !f.matchesCurrent() {
			return true
		}
		f.find = ""
		return false
	default:
		f.find = ""
		return false
	}
	query := strings.TrimPrefix(f.find, "/")
	n := len(c.Entries)
	for i := range n {
		index := (c.Index + step*(i+start) + n) % n
		if strings.Contains(c.Entries[index].Name, query) {
			f.browser.Move(index - c.Index)
			break
		}
	}
	return true
}
