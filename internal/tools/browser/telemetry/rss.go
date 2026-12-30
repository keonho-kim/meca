// Purpose: Publish browser process-tree measurements only while requested.
// Pattern: Shared diagnostic boundary around native process snapshots.
// Usage: Interactive and document controllers pass their owned browser or helper PID.
// Related: internal/tools/browser/telemetry/rss_unix.go, internal/tools/browser/telemetry/rss_windows.go.
package telemetry

import (
	"context"

	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

func Enabled(ctx context.Context) bool { return diagnostics.Enabled(ctx, diag.BrowserResident) }
func Observe(ctx context.Context, root int, operation string) {
	if root <= 1 || !Enabled(ctx) || ctx.Err() != nil {
		return
	}
	size, count := resident(ctx, root)
	if count > 0 {
		diagnostics.Log(ctx, diag.BrowserResident, "component", "browser", "operation", operation, "bytes", size, "count", count)
	}
}
