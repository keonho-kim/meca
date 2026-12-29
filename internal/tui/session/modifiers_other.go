//go:build !darwin

// Purpose: Leave modifier decoding to the terminal outside macOS.
// Pattern: Platform adapter.
// Usage: Composer keys rely on the delivered event.
// Related: internal/tui/session/modifiers_darwin.go.
package session

import "github.com/gdamore/tcell/v3"

func desktopModifiers() tcell.ModMask { return 0 }
