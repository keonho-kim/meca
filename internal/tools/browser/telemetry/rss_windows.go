// Purpose: Sample Windows browser memory only while debug observation is enabled.
// Pattern: Build-selected platform adapter.
// Usage: Browser controllers pass the owned root PID.
// Related: internal/processmemory/resident_windows.go.
package telemetry

import (
	"context"

	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/processmemory"
)

func Enabled(ctx context.Context) bool { return diagnostics.Enabled(ctx, diag.BrowserResident) }
func Observe(ctx context.Context, root int, operation string) {
	if root <= 1 || !Enabled(ctx) || ctx.Err() != nil {
		return
	}
	size, count := processmemory.TreeBytes(root, nil)
	if count != 0 {
		diagnostics.Log(ctx, diag.BrowserResident, "component", "browser", "operation", operation, "bytes", size, "count", count)
	}
}
