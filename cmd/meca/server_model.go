//go:build !tui

// Purpose: Bind provider setup, discovery and diagnosis to the server's credential and external host scope.
// Pattern: Model resource factory. Only preparation transfers client ownership.
// Usage: A server service borrows the three callbacks while the workspace is open.
// Related: internal/provider/setup/setup.go, cmd/meca/server_host.go.
package main

import (
	"context"

	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/diagnostic"
	"github.com/keonho-kim/meca/internal/provider/setup"
)

type serverModels struct {
	vault   *credentials.Vault
	host    *host.Registry
	current func() config.Config
}

func (m serverModels) prepare(ctx context.Context, next connection.Selection, key string, defaults setup.Defaults) (server.PreparedModel, error) {
	if next.External != nil {
		return prepareExternalServerModel(m.host, next, key)
	}
	prepared, err := setup.Prepare(ctx, next.Connection, key, next.Model, defaults, next, m.vault)
	if err != nil {
		return server.PreparedModel{}, err
	}
	return server.PreparedModel{Selection: prepared.Selection.Redacted(m.vault.Redact), Generator: prepared.Client, Close: prepared.Client.Close}, nil
}

func (m serverModels) diagnose(ctx context.Context, selected connection.Selection, key string) (connection.Capabilities, error) {
	cfg := m.current()
	p, err := m.prepare(ctx, selected, key, setup.Defaults{ContextLength: cfg.ContextLength})
	if err != nil {
		return connection.Capabilities{}, err
	}
	defer p.Close()
	settings := cfg.InferenceSettings()
	return diagnostic.Check(ctx, p.Generator, p.Selection, &settings)
}

func (m serverModels) discover(ctx context.Context, selected connection.Selection, key string, defaults setup.Defaults) ([]connection.ModelInfo, *connection.Selection, error) {
	if selected.External != nil {
		return discoverExternalServerModels(m.host, selected, key)
	}
	prepared, err := setup.Prepare(ctx, selected.Connection, key, selected.Model, defaults, selected, m.vault)
	if prepared.Client != nil {
		prepared.Client.Close()
	}
	return prepared.Models, prepared.Selection, err
}
