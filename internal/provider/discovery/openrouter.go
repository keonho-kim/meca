// Purpose: Read OpenRouter model limits and advertised reasoning controls without model-name rules.
// Pattern: HTTP metadata adapter.
// Usage: ListModels supplies model selection and PrepareModel with OpenRouter metadata.
// Related: internal/provider/discovery/discovery.go, internal/provider/connection/reasoning.go.
package discovery

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/identity"
	"github.com/keonho-kim/meca/internal/provider/transport"
)

type routerCatalog struct {
	Data []routerModel `json:"data"`
}

type routerModel struct {
	ID           string `json:"id"`
	Canonical    string `json:"canonical_slug"`
	Name         string `json:"name"`
	Architecture struct {
		Input  []string `json:"input_modalities"`
		Output []string `json:"output_modalities"`
	} `json:"architecture"`
	Parameters []string `json:"supported_parameters"`
	Pricing    struct {
		Prompt     string `json:"prompt"`
		Completion string `json:"completion"`
	} `json:"pricing"`
	ContextLength int `json:"context_length"`
	TopProvider   struct {
		ContextLength int `json:"context_length"`
		MaxCompletion int `json:"max_completion_tokens"`
	} `json:"top_provider"`
	Reasoning *struct {
		Efforts   json.RawMessage `json:"supported_efforts"`
		Default   string          `json:"default_effort"`
		Mandatory bool            `json:"mandatory"`
		Enabled   *bool           `json:"default_enabled"`
	} `json:"reasoning"`
}

func (c *Client) routerModels(ctx context.Context) (*routerCatalog, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.router == nil {
		c.router = &routerCatalog{}
		c.routerErr = transport.ReadMetadata(ctx, c.HTTP, http.MethodGet, c.url("models?sort=top-weekly"), nil, 16<<20, c.router)
		if c.routerErr == nil && (c.router.Data == nil || len(c.router.Data) > 10000) {
			c.routerErr = faults.Errorf(diagcatalog.DiscoveryInvalidOpenRouterModelCatalog)
		}
	}
	return c.router, c.routerErr
}

func (c *Client) identifyRouter(ctx context.Context, model string) (identity.Report, error) {
	listing, err := c.routerModels(ctx)
	if err != nil {
		return identity.Report{}, err
	}
	model, _ = connection.SplitOpenRouterModel(model)
	for i := range listing.Data {
		row := &listing.Data[i]
		if row.ID == model {
			var report identity.Report
			report.Add("/api/v1/models.canonical_slug", "original", row.Canonical)
			report.Add("/api/v1/models.name", "label", row.Name)
			return report, nil
		}
	}
	return identity.Report{Unavailable: true}, nil
}

func (c *Client) openRouterModels(ctx context.Context) ([]connection.ModelInfo, error) {
	listing, err := c.routerModels(ctx)
	if err != nil {
		return nil, err
	}
	// Keep the provider's weekly order for both the shortlist and full-catalog search.
	const maxRecommendations = 30
	models := make([]connection.ModelInfo, 0, len(listing.Data))
	seen := make(map[string]struct{}, len(listing.Data))
	recommended := 0
	for i := range listing.Data {
		row := &listing.Data[i]
		if _, duplicate := seen[row.ID]; duplicate {
			return nil, faults.Errorf(diagcatalog.DiscoveryInvalidOrDuplicateOpenRouterModelIDOr)
		}
		seen[row.ID] = struct{}{}
		info, err := row.info()
		if err != nil {
			return nil, err
		}
		if recommended < maxRecommendations && info.ImageInput.Supported() && slices.Contains(row.Architecture.Input, "text") &&
			len(row.Architecture.Output) == 1 && row.Architecture.Output[0] == "text" && slices.Contains(row.Parameters, "tools") {
			info.Listing.Recommended = true
			recommended++
		}
		models = append(models, info)
	}
	return models, nil
}

// A saved or manually entered ID may be outside the suggestion list.
func (c *Client) routerSelection(ctx context.Context, id string) (connection.ModelInfo, error) {
	listing, err := c.routerModels(ctx)
	if err != nil {
		return connection.ModelInfo{}, err
	}
	base, _ := connection.SplitOpenRouterModel(id)
	for i := range listing.Data {
		row := &listing.Data[i]
		if row.ID == base {
			info, err := row.info()
			info.ID = id
			return info, err
		}
	}
	return connection.ModelInfo{ID: id}, nil
}

func (row *routerModel) info() (connection.ModelInfo, error) {
	info := connection.ModelInfo{ID: row.ID, ContextWindow: row.ContextLength, MaxOutput: row.TopProvider.MaxCompletion}
	if strings.ContainsAny(row.ID, "\x00\r\n\x1b") || row.TopProvider.ContextLength < 0 {
		return info, faults.Errorf(diagcatalog.DiscoveryInvalidOrDuplicateOpenRouterModelIDOr)
	}
	if row.Architecture.Input != nil {
		info.ImageInput = connection.DeclaredImageInput(slices.Contains(row.Architecture.Input, "image"), "/api/v1/models.architecture.input_modalities")
	}
	info.Listing = &connection.ModelListing{Name: row.Name, Input: perMillion(row.Pricing.Prompt), Output: perMillion(row.Pricing.Completion)}
	if row.TopProvider.ContextLength > 0 && (info.ContextWindow == 0 || row.TopProvider.ContextLength < info.ContextWindow) {
		info.ContextWindow = row.TopProvider.ContextLength
	}
	if r := row.Reasoning; r != nil {
		options := &connection.Reasoning{On: true, Off: !r.Mandatory, DefaultOn: r.Enabled}
		if string(r.Efforts) == "null" {
			options.Levels = []string{"max", "xhigh", "high", "medium", "low", "minimal"}
		} else if len(r.Efforts) > 0 {
			var levels []string
			if err := json.Unmarshal(r.Efforts, &levels); err != nil {
				return info, faults.Errorf(diagcatalog.DiscoveryOpenRouterReasoningEfforts, err)
			}
			for _, level := range levels {
				if level != "none" {
					options.Levels = append(options.Levels, level)
				}
			}
		}
		if r.Default != "none" {
			options.Default = r.Default
		}
		info.Reasoning = options
	}
	if err := info.Check(); err != nil {
		return info, faults.Errorf(diagcatalog.DiscoveryOpenRouterModel, row.ID, err)
	}

	return info, nil
}

func perMillion(raw string) string {
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n*1e6, 0) {
		return ""
	}
	return strconv.FormatFloat(n*1e6, 'g', 12, 64)
}
