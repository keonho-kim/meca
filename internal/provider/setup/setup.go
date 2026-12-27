// Purpose: Prepare a model connection from metadata and transfer client ownership.
// Pattern: Connection setup use case.
// Usage: Session workers call Prepare, then adopt or close the returned client.
// Related: internal/provider/connection/reasoning_options.go, internal/provider/discovery/client.go, internal/tui/session/model.go.
package setup

import (
	"context"
	"os"
	"strings"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/diagnostic"
	"github.com/keonho-kim/meca/internal/provider/httpclient"
	"github.com/keonho-kim/meca/internal/provider/selection"
)

type Credentials interface {
	Remember(string) error
	Get(context.Context, string, string) (string, error)
}

type Defaults struct {
	ContextLength int
	Thinking      *bool
}

type Prepared struct {
	Client    *httpclient.Client
	Models    []connection.ModelInfo
	Selection *connection.Selection
}

func Prepare(ctx context.Context, connectionValue connection.Connection, key, model string, defaults Defaults, previous connection.Selection, credentials Credentials) (prepared Prepared, err error) {
	if err := ctx.Err(); err != nil {
		return prepared, err
	}
	client, err := openClient(ctx, connectionValue, key, credentials)
	if err != nil {
		return prepared, err
	}
	defer func() {
		if prepared.Client == nil && client != nil {
			client.Close()
		}
	}()
	catalog := client.Discovery()
	selected := connection.Selection{Connection: connectionValue, Model: model}
	if model == "" {
		prepared.Models, err = catalog.ListModels(ctx)
		prepared.Selection = &selected
		return prepared, err
	}
	report, err := catalog.Identify(ctx, model)
	if err != nil {
		if ctx.Err() != nil {
			return prepared, ctx.Err()
		}
		report.Incomplete = true
	}
	selected.Identity = &report
	info, discoveryErr := catalog.PrepareModel(ctx, model)
	if discoveryErr != nil {
		if ctx.Err() != nil {
			return prepared, ctx.Err()
		}
		info = connection.ModelInfo{ID: model, ImageInput: info.ImageInput, Notice: "Model discovery unavailable: " + discoveryErr.Error()}
		if connectionValue.Kind == connection.OpenAI || connectionValue.Kind == connection.Claude {
			info = connection.WithChatCapabilities(connectionValue.Kind, info)
		}
	}
	if defaults.ContextLength != 0 {
		if err := client.SetContextLength(defaults.ContextLength); err != nil {
			return prepared, err
		}
	}
	if err := client.BindModel(info); err != nil {
		return prepared, err
	}
	if err := prepareImage(ctx, client, connectionValue.Kind, &info); err != nil {
		return prepared, err
	}
	selected.Details = &info
	options := connection.ReasoningOptions(connectionValue.Kind, &info)
	selected.ThinkingSupported = diagnostic.ThinkingControl(connectionValue.Kind, &info)
	selected.Thinking = defaults.Thinking
	if previous.Connection.ID == connectionValue.ID && previous.Model == model {
		selected.Thinking = previous.Thinking
		selected.ReasoningEffort = previous.ReasoningEffort
	}
	if selected.Thinking != nil && (*selected.Thinking && !options.Enabled() || !*selected.Thinking && !options.Off) {
		return prepared, faults.Errorf(diagcatalog.SetupSavedThinkingChoiceIsUnavailableConnectUsing)
	}
	if err := options.CheckEffort(selected.Effort()); err != nil {
		return prepared, err
	}
	prepared.Client, prepared.Selection = client, &selected
	return prepared, nil
}

// ValidateDefault checks provider metadata without generating output or probing images.
func ValidateDefault(ctx context.Context, selected connection.Selection, key string, credentials Credentials) error {
	client, err := openClient(ctx, selected.Connection, key, credentials)
	if err != nil {
		return err
	}
	defer client.Close()
	catalog := client.Discovery()
	info, err := catalog.LookupModel(ctx, selected.Model)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return faults.New(diagcatalog.Unavailable, diagcatalog.ModelConfigDiscovery)
	}
	if info.ID == "" {
		return faults.New(diagcatalog.NotFound, diagcatalog.ModelConfigNotFound)
	}
	selected.Details = &info
	return selection.Validate(selected)
}

func openClient(ctx context.Context, c connection.Connection, key string, credentials Credentials) (*httpclient.Client, error) {
	key, err := resolveCredential(ctx, c, key, credentials)
	if err != nil {
		return nil, err
	}
	return httpclient.NewClient(c, key)
}

// Environment keys are used only by the connection. Commit receives the form value separately.
func resolveCredential(ctx context.Context, c connection.Connection, key string, credentials Credentials) (string, error) {
	if key = strings.Trim(key, " \t"); key != "" {
		return key, nil
	}
	if c.CredentialRef != "" {
		if credentials == nil {
			return "", faults.Errorf(diagcatalog.SetupCredentialStoreIsRequiredForSavedConnection)
		}
		return credentials.Get(ctx, c.CredentialRef, c.CredentialScope())
	}
	name := c.EnvironmentKey()
	if name == "" {
		return "", nil
	}
	if credentials == nil {
		return "", faults.Errorf(diagcatalog.SetupCredentialStoreIsRequiredForSavedConnection)
	}
	key = strings.Trim(os.Getenv(name), " \t")
	if err := credentials.Remember(key); err != nil {
		return "", err
	}
	return key, nil
}
