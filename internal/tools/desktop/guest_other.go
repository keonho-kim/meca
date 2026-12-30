//go:build !darwin

// Purpose: Validate ordinary executable paths without macOS application bundles.
// Pattern: Explicit build boundary.
// Usage: Other platforms launch binaries through their own process owner.
// Related: internal/tools/desktop/environment.go.
package desktop

import "context"

// ExecutablePath keeps the selected executable on platforms without app bundles.
func ExecutablePath(_ context.Context, path string) (string, error) { return path, nil }
