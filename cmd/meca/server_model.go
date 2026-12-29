//go:build !tui

// Purpose: Prepare an owned server model client without persisting selections or credentials.
// Pattern: Composition root model I/O boundary.
// Usage: Server idle-only model commands call prepareServerModel and adopt its client.
// Related: internal/provider/setup/setup.go, internal/commands/server/settings.go, cmd/meca/server.go.
package main

import (
	"context"
	"github.com/keonho-kim/meca/internal/host"

	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/setup"
)

func prepareServerModel(ctx context.Context, next connection.Selection, credential string, defaults setup.Defaults, vault *credentials.Vault, executionHost *host.Registry) (server.PreparedModel, error) {
	if next.External != nil {
		return prepareExternalServerModel(executionHost, next, credential)
	}
	if err := vault.Remember(credential); err != nil {
		return server.PreparedModel{}, err
	}
	prepared, err := setup.Prepare(ctx, next.Connection, credential, next.Model, defaults, next, vault)
	if err != nil {
		return server.PreparedModel{}, err
	}
	return server.PreparedModel{Selection: prepared.Selection.Redacted(vault.Redact), Generator: prepared.Client, Close: prepared.Client.Close}, nil
}
