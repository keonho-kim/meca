//go:build !linux

// Purpose: Bind a local desktop when its native executable is installed.
// Pattern: Build-selected capability composition.
// Usage: Local executors omit an unavailable capability.
// Related: internal/tools/desktop/relay_linux.go, internal/tools/local/executor.go.
package desktop

import "github.com/keonho-kim/meca/internal/runtime/surface"

func Bind(state, base string, redact func(string) string, o surface.Observer) Client {
	if s := New(state, base, redact, o); s != nil {
		return s
	}
	return nil
}
