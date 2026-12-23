// Purpose: Present OpenAI conversation models by release date while retaining direct ID lookup.
// Pattern: Provider catalog adapter.
// Usage: ListModels requests suggestions and LookupModel selects an exact ID.
// Related: internal/provider/connection/openai.go, internal/provider/discovery/model_settings.go.
package discovery

import (
	"context"

	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type openAIRow struct {
	ID string
}

func (c *Client) openAICatalog(ctx context.Context) ([]openAIRow, error) {
	var response struct{ Data []openAIRow }
	if err := readMetadata(ctx, c, c.url("models"), &response); err != nil {
		return nil, err
	}
	rows := response.Data
	if rows == nil {
		return nil, fault.Errorf(catalog.DiscoveryUnsupportedModelListFormatEnterModelID)
	}
	if len(rows) > 10000 {
		return nil, fault.Errorf(catalog.DiscoveryTooManyModels)
	}
	return rows, nil
}

func (c *Client) openAIModels(ctx context.Context) ([]connection.ModelInfo, error) {
	rows, err := c.openAICatalog(ctx)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(rows))
	models := make([]connection.ModelInfo, 0, len(rows))
	for _, m := range rows {
		if !connection.ValidExternalID(m.ID) {
			return nil, fault.Errorf(catalog.DiscoveryInvalidModelID)
		}
		if seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		models = append(models, connection.ModelInfo{ID: m.ID})
	}
	return models, nil
}

// Preserve exact serving IDs, including manual aliases outside the suggestions.
func (c *Client) openAISelection(ctx context.Context, id string) (connection.ModelInfo, error) {
	rows, err := c.openAICatalog(ctx)
	if err != nil {
		return connection.ModelInfo{}, err
	}
	for _, row := range rows {
		if row.ID != id {
			continue
		}
		return connection.WithChatCapabilities(connection.OpenAI, connection.ModelInfo{ID: id}), nil
	}
	return connection.ModelInfo{}, nil
}
