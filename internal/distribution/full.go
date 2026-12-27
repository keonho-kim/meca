//go:build !tui && !server

// Purpose: Select the full executable for ordinary source builds.
// Pattern: Build constraint selection.
// Usage: Go includes this constant when both tui and server tags are absent.
// Related: internal/distribution/variants.go, scripts/release/build.sh.
package distribution

const Name = Full
