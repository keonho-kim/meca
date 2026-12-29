//go:build server && !tui

// Purpose: Keep server-only composition free of browser and desktop adapters.
// Pattern: Build-selected composition boundary.
// Usage: runServer calls these after startup has rejected UI options.
// Related: cmd/meca/server.go, internal/commands/startup/server.go.
package main

import (
	"context"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/serverapi"
)

func configureUI(_ *serverapi.Options, enabled bool) (func(context.Context) (string, error), error) {
	if enabled {
		return nil, fault.New(diag.FailedPrecondition, diag.DistributionUIFullRequired)
	}
	return nil, nil
}

func announceUI(context.Context, string, func() string) (bool, error) { return false, nil }
