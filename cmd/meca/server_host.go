//go:build !tui

// Purpose: Bind external model and tool adapters only at the server composition boundary.
// Pattern: Composition root for optional host execution.
// Usage: Project factories and model commands share the process-owned Registry.
// Related: cmd/meca/server_resources.go, internal/provider/external, internal/tools/routing.
package main

import (
	"context"

	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/config"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/diagnostic"
	"github.com/keonho-kim/meca/internal/provider/external"
	selectioncheck "github.com/keonho-kim/meca/internal/provider/selection"
	"github.com/keonho-kim/meca/internal/tools/local"
	"github.com/keonho-kim/meca/internal/tools/routing"
)

func prepareExternalServerModel(r *host.Registry, selected connection.Selection, key string) (server.PreparedModel, error) {
	if r == nil {
		return server.PreparedModel{}, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	if key != "" {
		return server.PreparedModel{}, fault.New(diag.InvalidArgument, diag.HostInvalid, "external credential")
	}
	next, err := r.Selection(*selected.External)
	if err != nil {
		return server.PreparedModel{}, err
	}
	if selected.Model != "" && selected.Model != next.Model {
		return server.PreparedModel{}, fault.New(diag.Conflict, diag.HostConflict)
	}
	next.Thinking, next.ReasoningEffort = selected.Thinking, selected.ReasoningEffort
	options := connection.ReasoningOptions("", next.Details)
	next.ThinkingSupported = options.Toggleable()
	if err := selectioncheck.Validate(next); err != nil {
		return server.PreparedModel{}, err
	}
	g, err := external.New(r, next)
	if err != nil {
		return server.PreparedModel{}, err
	}
	return server.PreparedModel{Selection: next, Generator: g, Close: g.Close}, nil
}
func diagnoseExternalServerModel(ctx context.Context, r *host.Registry, s connection.Selection, key string, cfg config.Config) (connection.Capabilities, error) {
	p, err := prepareExternalServerModel(r, s, key)
	if err != nil {
		return connection.Capabilities{}, err
	}
	defer p.Close()
	settings := cfg.InferenceSettings()
	return diagnostic.Check(ctx, p.Generator, p.Selection, &settings)
}
func discoverExternalServerModels(r *host.Registry, s connection.Selection, key string) ([]connection.ModelInfo, *connection.Selection, error) {
	if r == nil {
		return nil, nil, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	if key != "" {
		return nil, nil, fault.New(diag.InvalidArgument, diag.HostInvalid, "external credential")
	}
	_, catalog := r.Catalog()
	if catalog.App != s.External.App || catalog.Version != s.External.Version {
		return nil, nil, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	var models []connection.ModelInfo
	for _, m := range catalog.Models {
		models = append(models, m.Info)
	}
	if s.External.Ref != "" {
		p, err := r.Selection(*s.External)
		return models, &p, err
	}
	return models, nil, nil
}
func bindServerTools(r *host.Registry) func(context.Context, host.Context, agentrequest.Tools) (agentrequest.Tools, error) {
	return func(_ context.Context, c host.Context, tools agentrequest.Tools) (agentrequest.Tools, error) {
		if r == nil {
			return nil, fault.New(diag.Unavailable, diag.HostUnavailable)
		}
		local, ok := tools.(*local.Executor)
		if !ok {
			return nil, fault.New(diag.InvalidArgument, diag.HostInvalid, "local tool owner")
		}
		return routing.New(local, r, c)
	}
}
