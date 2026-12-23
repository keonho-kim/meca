// Purpose: Read Gemini model metadata and order conversational GenerateContent models.
// Pattern: Native provider adapter for paged metadata and single-model lookups.
// Usage: Cloud discovery collects pages before applying the Gemini ordering.
// Related: internal/provider/discovery/cloud.go, internal/provider/connection/gemini.go.
package discovery

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type geminiModel struct {
	Thinking *bool    `json:"thinking"`
	Name     string   `json:"name"`
	Input    int      `json:"inputTokenLimit"`
	Output   int      `json:"outputTokenLimit"`
	Methods  []string `json:"supportedGenerationMethods"`
}

func (row geminiModel) info() connection.ModelInfo {
	info := connection.ModelInfo{ID: strings.TrimPrefix(row.Name, "models/"), ContextWindow: row.Input, MaxInput: row.Input, MaxOutput: row.Output, ThoughtSummary: row.Thinking}
	return info
}

func (c *Client) geminiPage(ctx context.Context, cursor string, values []connection.ModelInfo) ([]connection.ModelInfo, string, error) {
	endpoint := c.url("models") + "?pageSize=1000"
	if cursor != "" {
		endpoint += "&pageToken=" + url.QueryEscape(cursor)
	}
	var page struct {
		Models []geminiModel `json:"models"`
		Next   string        `json:"nextPageToken"`
	}
	if err := readMetadata(ctx, c, endpoint, &page); err != nil {
		return nil, "", err
	}
	if page.Models == nil {
		return nil, "", fault.Errorf(catalog.DiscoveryInvalidGeminiModelCatalog)
	}
	for _, row := range page.Models {
		if slices.Contains(row.Methods, "generateContent") {
			values = append(values, row.info())
		}
	}
	return values, page.Next, nil
}

func (c *Client) geminiSelection(ctx context.Context, model string) (connection.ModelInfo, error) {
	var row geminiModel
	if err := readMetadata(ctx, c, c.url("models/")+url.PathEscape(strings.TrimPrefix(model, "models/")), &row); err != nil {
		return connection.ModelInfo{}, err
	}
	return row.info(), nil
}
