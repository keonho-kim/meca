// Purpose: Discover bounded server model catalogs through documented provider endpoints.
// Pattern: HTTP discovery adapter.
// Usage: Client.ListModels is used by provider setup.
// Related: internal/provider/discovery/client.go, internal/provider/connection/models.go.

package discovery

import (
	"context"
	"sort"
	"strings"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	modelconn "github.com/keonho-kim/meca/internal/provider/connection"
)

func (client *Client) ListModels(ctx context.Context) (models []modelconn.ModelInfo, err error) {
	switch kind := client.Connection.Kind; kind {
	case modelconn.OpenAI, modelconn.Gemini, modelconn.Claude:
		if kind == modelconn.OpenAI {
			models, err = client.openAIModels(ctx)
		} else {
			models, err = client.cloudModels(ctx)
		}
		if err != nil {
			return nil, err
		}
		return modelconn.ChatSuggestions(kind, models), nil
	}
	if client.Connection.Kind == modelconn.OpenRouter {
		return client.openRouterModels(ctx)
	}
	endpoint := client.url("models")
	if client.Connection.Kind == modelconn.Ollama {
		endpoint = client.url("tags")
	}
	if client.Connection.Kind == modelconn.LMStudio {
		endpoint = client.serverRoot() + "/api/v1/models"
	}
	var listing struct {
		Models []struct {
			Name string `json:"name"`
			Key  string `json:"key"`
			Type string `json:"type"`
		} `json:"models"`
		Data []struct {
			ID            string `json:"id"`
			ContextWindow int    `json:"max_model_len"`
			Runtime       int    `json:"context_length"`
			Maximum       int    `json:"max_context_length"`
			Native        int    `json:"native_context_length"`
		} `json:"data"`
	}
	if err := readMetadata(ctx, client, endpoint, &listing); err != nil {
		return nil, err
	}
	if listing.Models == nil && listing.Data == nil {
		return nil, faults.Errorf(diagcatalog.DiscoveryUnsupportedModelListFormatEnterModelID)
	}
	seen := make(map[string]bool)
	appendModel := func(id string, contextWindow int) error {
		if id == "" || len(id) > 512 || strings.ContainsAny(id, "\x00\r\n\x1b") {
			return faults.Errorf(diagcatalog.DiscoveryInvalidModelID)
		}
		if !seen[id] {
			models = append(models, modelconn.ModelInfo{ID: id, ContextWindow: contextWindow})
			seen[id] = true
		}
		if len(models) > 10000 {
			return faults.Errorf(diagcatalog.DiscoveryTooManyModels)
		}
		return nil
	}
	for _, model := range listing.Models {
		if model.Type != "" && model.Type != "llm" {
			continue
		}
		id := model.Name
		if model.Key != "" {
			id = model.Key
		}
		if err := appendModel(id, 0); err != nil {
			return nil, err
		}
	}
	for _, model := range listing.Data {
		window := model.ContextWindow
		if client.Connection.Kind == modelconn.UnslothStudio {
			// A loaded model can have a smaller KV window than the advertised maximum.
			for _, n := range []int{model.Runtime, model.Maximum, model.Native} {
				if n > 0 {
					window = n
					break
				}
			}
		}
		if err := appendModel(model.ID, window); err != nil {
			return nil, err
		}
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	return models, nil
}
