// Purpose: Dispatch provider metadata discovery and validate the resulting model binding.
// Pattern: Simple Module.
// Usage: Setup calls PrepareModel before model diagnostics.
// Related: internal/provider/discovery/ollama_settings.go, internal/provider/discovery/lmstudio_settings.go.
package discovery

import (
	"context"

	"github.com/keonho-kim/meca/internal/provider/connection"
)

// LookupModel returns an empty ID when the provider did not list the requested model.
func (c *Client) LookupModel(ctx context.Context, model string) (connection.ModelInfo, error) {
	switch c.Connection.Kind {
	case connection.OpenAI:
		return c.openAISelection(ctx, model)
	case connection.OpenRouter:
		return c.routerSelection(ctx, model)
	case connection.Claude, connection.Gemini:
		return c.cloudModel(ctx, model)
	case connection.Ollama:
		return c.prepareOllama(ctx, model)
	case connection.LMStudio:
		return c.prepareLmstudio(ctx, model)
	case connection.LiteLLM:
		return c.liteLLMLimits(ctx, model)
	}
	models, err := c.ListModels(ctx)
	if err != nil {
		return connection.ModelInfo{}, err
	}
	for _, row := range models {
		if row.ID == model {
			return row, nil
		}
	}
	return connection.ModelInfo{}, nil
}

// PrepareModel also accepts manually configured aliases absent from a catalog.
func (c *Client) PrepareModel(ctx context.Context, model string) (connection.ModelInfo, error) {
	info, err := c.LookupModel(ctx, model)
	if info.ID == "" {
		info.ID = model
		if c.Connection.Kind == connection.OpenAI || c.Connection.Kind == connection.Claude {
			info = connection.WithChatCapabilities(c.Connection.Kind, info)
		}
	}
	if c.imageModel == model {
		info.ImageInput = c.imageInput
	}
	if err != nil {
		return info, err
	}
	return info, info.Check()
}
