//go:build !windows

// Purpose: Leave ordinary paste and copy to existing terminal and macOS backends.
// Pattern: Build-selected platform adapter.
// Usage: Native clipboard shortcuts are bound only in local Windows sessions.
// Related: internal/tui/session/clipboard.go.
package session

import (
	"context"
	"os"

	"github.com/gdamore/tcell/v3"
)

func windowsCopy(context.Context, string) error  { return os.ErrInvalid }
func (a *app) windowsPaste(*tcell.EventKey) bool { return false }
