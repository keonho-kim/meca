// Purpose: Read or update the global model without creating an agent or conversation.
// Pattern: CLI adapter over the provider and shared model change services.
// Usage: start dispatches meca config after acquiring the state lease.
// Related: internal/commands/startup/model_config.go, internal/commands/modelchange/default.go.
package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/rivo/uniseg"

	"github.com/keonho-kim/meca/internal/commands/modelchange"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/locale"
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
		return printDefaultModel(out, locale.Resolve(ctx, cfg.Language), current)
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
		return printDefaultModel(out, locale.Resolve(ctx, cfg.Language), current)
	}
	vault := &credentials.Vault{State: state}

	if err := setup.ValidateDefault(ctx, next, key, vault); err != nil {
		return err
	}
	selected, _, err := modelchange.SaveDefault(ctx, vault, current, next, key, func(ctx context.Context, apply func(*config.Config)) (config.Config, error) {
		return config.Update(ctx, state, apply)
	})
	if err != nil {
		return err
	}
	return printDefaultModel(out, locale.Resolve(ctx, cfg.Language), selected)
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

func printDefaultModel(out io.Writer, lang locale.Language, selected connection.Selection) error {
	t := lang.Text
	if selected.Model == "" {
		_, err := fmt.Fprintln(out, t("noDefaultModel"), "meca config --provider ID --model ID")
		return err
	}
	type field struct{ key, value string }
	rows := make([]field, 0, 7)
	if selected.External != nil {
		rows = append(rows, field{"External host", selected.External.App}, field{"model", selected.Model})
	} else {
		conn := selected.Connection
		source := t("Not set")
		if conn.CredentialRef != "" {
			source = t("Saved")
		} else if name := conn.EnvironmentKey(); name != "" {
			source = t("Environment") + " (" + name + ")"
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
		model, route := selected.Model, ""
		if conn.Kind == connection.OpenRouter {
			var suffix string
			model, suffix = connection.SplitOpenRouterModel(model)
			route = t("Standard (Balanced)")
			switch suffix {
			case connection.Floor:
				route = t("Cheapest (Floor)")
			case connection.Nitro:
				route = t("Fastest (Nitro)")
			}
		}
		rows = append(rows, field{"Provider", string(conn.Kind)}, field{"Endpoint", conn.Endpoint}, field{"model", model})
		if route != "" {
			rows = append(rows, field{"Routing", route})
		}
		rows = append(rows, field{"thinking", thinking}, field{"effort", level}, field{"API Key", source})
	}
	width := 0
	for i := range rows {
		rows[i].key = t(rows[i].key)
		width = max(width, uniseg.StringWidth(rows[i].key))
	}
	for _, row := range rows {
		if _, err := fmt.Fprintln(out, row.key+strings.Repeat(" ", width-uniseg.StringWidth(row.key)+2)+row.value); err != nil {
			return err
		}
	}
	return nil
}
