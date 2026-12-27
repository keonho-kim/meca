// Purpose: Discover bounded server model catalogs through documented provider endpoints.
// Pattern: HTTP discovery adapter.
// Usage: Client.ListModels is used by provider setup.
// Related: internal/provider/discovery/client.go, internal/provider/connection/models.go.

package discovery

import (
	"context"
	"encoding/json"
	"slices"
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
			ID            string          `json:"id"`
			Meta          json.RawMessage `json:"meta"`
			Architecture  json.RawMessage `json:"architecture"`
			ContextWindow int             `json:"max_model_len"`
			Runtime       int             `json:"context_length"`
			Maximum       int             `json:"max_context_length"`
			Native        int             `json:"native_context_length"`
		} `json:"data"`
	}
	if err := readMetadata(ctx, client, endpoint, &listing); err != nil {
		return nil, err
	}
	if listing.Models == nil && listing.Data == nil {
		return nil, faults.Errorf(diagcatalog.DiscoveryUnsupportedModelListFormatEnterModelID)
	}
	seen := make(map[string]bool)
	appendModel := func(info modelconn.ModelInfo) error {
		id := info.ID
		if id == "" || len(id) > 512 || strings.ContainsAny(id, "\x00\r\n\x1b") {
			return faults.Errorf(diagcatalog.DiscoveryInvalidModelID)
		}
		if !seen[id] {
			models = append(models, info)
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
		if err := appendModel(modelconn.ModelInfo{ID: id}); err != nil {
			return nil, err
		}
	}
	for _, model := range listing.Data {
		info := modelconn.ModelInfo{ID: model.ID, ContextWindow: model.ContextWindow}
		// Optional fields vary across compatible servers. A loaded slot's
		// capacity is distinct from the training window and tokenizer API.
		var meta struct {
			Context int `json:"n_ctx"`
		}
		if len(model.Meta) > 0 && json.Unmarshal(model.Meta, &meta) == nil && meta.Context > 0 {
			info.ContextWindow = meta.Context
			info.SkipChatTokenizer = client.Connection.Kind == modelconn.VLLM && model.ContextWindow == 0
		}
		var arch struct {
			Input []string `json:"input_modalities"`
		}
		if len(model.Architecture) > 0 && json.Unmarshal(model.Architecture, &arch) == nil && len(arch.Input) > 0 {
			info.ImageInput = modelconn.DeclaredImageInput(slices.Contains(arch.Input, "image"), "/v1/models.architecture.input_modalities")
		}
		if client.Connection.Kind == modelconn.UnslothStudio {
			// A loaded model can have a smaller KV window than the advertised maximum.
			for _, n := range []int{model.Runtime, model.Maximum, model.Native} {
				if n > 0 {
					info.ContextWindow = n
					break
				}
			}
		}
		if err := appendModel(info); err != nil {
			return nil, err
		}
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	return models, nil
}
