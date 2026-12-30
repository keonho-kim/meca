//go:build !darwin

// Purpose: Reject macOS guest payloads outside the Apple virtualization provider.
// Pattern: Explicit build boundary.
// Usage: Other platforms launch binaries through their own process owner.
// Related: internal/tools/desktop/environment.go.
package desktop

import (
	"context"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// ExecutablePath keeps the selected executable on platforms without app bundles.
func ExecutablePath(_ context.Context, path string) (string, error) { return path, nil }
func (*environment) stageGuestApp(context.Context, string) error {
	return fault.Errorf(diag.DesktopUnsupported)
}
