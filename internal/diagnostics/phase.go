// Purpose: Measure an execution boundary without publishing input or result bodies.
// Pattern: Opt-in diagnostic timing.
// Usage: Pass a constant phase and its start time at the point of completion.
// Related: internal/diagnostics/catalog/events.go, internal/diagnostics/reporter.go.
package diagnostics

import (
	"context"
	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"time"
)

func Phase(ctx context.Context, name string, start time.Time) {
	if Enabled(ctx, catalog.RuntimePhase) {
		Log(ctx, catalog.RuntimePhase, "phase", name, "duration_ms", time.Since(start).Milliseconds())
	}
}
