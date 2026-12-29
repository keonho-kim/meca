//go:build !windows

// Purpose: Leave ordinary paste to the terminal outside native Windows.
// Pattern: Build-selected platform adapter.
// Usage: The key dispatcher calls this before processing regular input.
// Related: internal/tui/session/clipboard.go.
package session

import "github.com/gdamore/tcell/v3"

func (a *app) windowsPaste(*tcell.EventKey) bool { return false }
