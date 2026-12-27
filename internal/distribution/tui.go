//go:build tui

// Purpose: Select the terminal-only executable at compilation.
// Pattern: Build constraint selection.
// Usage: Go includes this constant for the tui adapter build.
// Related: internal/distribution/variants.go, scripts/release/distributions.sh.
package distribution

const Name = TUI
