// Purpose: Sample Windows browser memory only while debug observation is enabled.
// Pattern: Build-selected platform adapter.
// Usage: Browser controllers pass the owned root PID.
// Related: internal/processmemory/resident_windows.go.
package telemetry

import (
	"context"

	"github.com/keonho-kim/meca/internal/processmemory"
)

func resident(_ context.Context, root int) (uint64, int) { return processmemory.TreeBytes(root, nil) }
