//go:build windows || darwin

// Purpose: Run the local OS folder chooser with bounded output and cancellation.
// Pattern: One-shot process adapter.
// Usage: Called by the macOS and Windows pickers only.
// Related: internal/desktop/folderpicker/picker.go, internal/runtime/surface/output.go.
package folderpicker

import (
	"context"
	"os/exec"
	"time"

	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func run(ctx context.Context, name string, arguments ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, arguments...)
	cmd.WaitDelay = time.Second
	output := &surface.Output{Limit: 16 << 10}
	cmd.Stdout = output
	err := cmd.Run()
	return string(output.Bytes()), err
}
