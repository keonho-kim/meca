//go:build server

// Purpose: Select the API-only executable at compilation.
// Pattern: Build constraint selection.
// Usage: Go includes this constant for the server adapter build.
// Related: internal/distribution/variants.go, scripts/release/distributions.sh.
package distribution

const Name = Server
