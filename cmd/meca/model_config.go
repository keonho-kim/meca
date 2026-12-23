// Purpose: Read or update the global model without creating an agent or conversation.
// Pattern: CLI adapter over the provider and shared model change services.
// Usage: start dispatches meca config after acquiring the state lease.
// Related: internal/commands/startup/model_config.go, internal/commands/modelchange/default.go.
package main

import (
	"context"
	"fmt"
	"io"

	"github.com/keonho-kim/meca/internal/commands/modelchange"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/setup"
)

func runModelConfig(ctx context.Context, state string, opts startup.ModelConfig, out io.Writer) error {
	cfg, err := config.Load(state)
	if err != nil {
		return err
	}
	current, err := modelchange.ConfiguredSelection(cfg.Model)
	if err != nil {
		return err
	}
	if opts == (startup.ModelConfig{}) {
		return printDefaultModel(out, current)
	}
	next, err := requestedModel(current, opts)
	if err != nil {
		return err
	}
	key, err := modelchange.ParseCredential(opts.Key)
	if err != nil {
		return err
	}
	if key == "" && modelchange.SameSettings(current, next) {
		return printDefaultModel(out, current)
	}
	vault := &credentials.Vault{State: state}
	if err := vault.Remember(key); err != nil {
		return err
	}
	if err := setup.ValidateDefault(ctx, next, key, vault); err != nil {
		return err
	}
	selected, _, err := modelchange.SaveDefault(ctx, vault, current, next, key, func(ctx context.Context, apply func(*config.Config)) (config.Config, error) {
		return config.Update(ctx, state, apply)
	})
	if err != nil {
		return err
	}
	return printDefaultModel(out, selected)
}

func requestedModel(current connection.Selection, opts startup.ModelConfig) (connection.Selection, error) {
	kind, endpoint, model := current.Connection.Kind, current.Connection.Endpoint, current.Model
	if opts.Provider != "" && (current.External != nil || connection.ProviderKind(opts.Provider) != kind) {
		kind, endpoint, model = connection.ProviderKind(opts.Provider), "", ""
	}
	if opts.Endpoint != "" {
		endpoint = opts.Endpoint
	}
	if opts.Model != "" {
		model = opts.Model
	}
	if (current.External != nil && opts.Provider == "") || kind == "" || model == "" {
		return connection.Selection{}, fault.New(catalog.InvalidArgument, catalog.ModelConfigRequired)
	}
	if !connection.ValidExternalID(model) {
		return connection.Selection{}, fault.New(catalog.InvalidArgument, catalog.DiscoveryInvalidModelID)
	}
	conn, err := connection.New(kind, endpoint)
	if err != nil {
		return connection.Selection{}, err
	}
	next := connection.Selection{Connection: conn, Model: model}
	if conn.ID == current.Connection.ID {
		next.Connection.CredentialRef = current.Connection.CredentialRef
		if model == current.Model {
			next.Thinking, next.ReasoningEffort = current.Thinking, current.ReasoningEffort
		}
	}
	switch opts.Thinking {
	case "auto":
		next.Thinking, next.ReasoningEffort = nil, nil
	case "off":
		next.Thinking, next.ReasoningEffort = new(false), nil
	case "on":
		next.Thinking = new(true)
	}
	switch opts.Level {
	case "":
	case "auto":
		next.ReasoningEffort = nil
	default:
		if err := connection.CheckEffortName(opts.Level); err != nil {
			return connection.Selection{}, err
		}
		next.Thinking, next.ReasoningEffort = new(true), &opts.Level
	}
	return next, nil
}

func printDefaultModel(out io.Writer, selected connection.Selection) error {
	if selected.Model == "" {
		_, err := fmt.Fprintln(out, catalog.Text(catalog.ModelConfigEmpty))
		return err
	}
	if selected.External != nil {
		_, err := fmt.Fprintf(out, "External host   %s\nModel           %s\n", selected.External.App, selected.Model)
		return err
	}
	conn := selected.Connection
	source := "Not set"
	if conn.CredentialRef != "" {
		source = "Saved"
	} else if name := conn.EnvironmentKey(); name != "" {
		source = "Environment (" + name + ")"
	}
	thinking := "auto"
	if selected.Thinking != nil {
		thinking = "off"
		if *selected.Thinking {
			thinking = "on"
		}
	}
	level := selected.Effort()
	if level == "" {
		level = "auto"
	}
	model, routing := selected.Model, ""
	if conn.Kind == connection.OpenRouter {
		var suffix string
		model, suffix = connection.SplitOpenRouterModel(model)
		route := "Standard (Balanced)"
		switch suffix {
		case connection.Floor:
			route = "Cheapest (Floor)"
		case connection.Nitro:
			route = "Fastest (Nitro)"
		}
		routing = "\nRouting         " + route
	}
	_, err := fmt.Fprintf(out, "Provider        %s\nEndpoint        %s\nModel           %s%s\nThinking        %s\nThinking level  %s\nAPI key         %s\n",
		conn.Kind, conn.Endpoint, model, routing, thinking, level, source)
	return err
}
