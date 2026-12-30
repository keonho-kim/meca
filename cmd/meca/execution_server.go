//go:build server && !tui

// Purpose: Dispatch the API-only executable without terminal adapters.
// Pattern: Build-selected composition root.
// Usage: start passes a server mode already checked by startup.
// Related: cmd/meca/main.go, cmd/meca/server.go.
package main

import (
	"context"

	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
)

func runClipboardWorker([]string) (bool, int) { return false, 0 }

func runMode(ctx context.Context, mode startup.Mode, cfg config.Config, home string, vault *credentials.Vault, sessions *sqlite.Sessions, web *browser.Engine) error {
	return runServer(ctx, mode, cfg, home, vault, sessions, web)
}

func chooseExtensions(context.Context, string, locale.Language) ([]string, error) { return nil, nil }

func setupVM(context.Context, string, locale.Language) error {
	return fault.Errorf(diag.DistributionServerOnly)
}
