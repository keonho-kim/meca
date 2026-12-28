// Purpose: Read active local model windows and conservative LiteLLM deployment limits.
// Pattern: Provider metadata adapters.
// Usage: PrepareModel binds these serving limits before client ownership transfers.
// Related: internal/provider/discovery/model_settings.go, internal/provider/connection/models.go.
package discovery

import (
	"context"
	"net/http"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/transport"
)

func (c *Client) ollamaContext(ctx context.Context, model string) (int, error) {
	var listing struct {
		Models []struct {
			Name, Model string
			Context     int `json:"context_length"`
		} `json:"models"`
	}
	if err := transport.ReadStreamingMetadata(ctx, c.HTTP, http.MethodGet, c.url("ps"), nil, 16<<20, &listing); err != nil {
		return 0, err
	}
	if listing.Models == nil || len(listing.Models) > 10000 {
		return 0, faults.Errorf(diagcatalog.DiscoveryInvalidRunningModelList)
	}
	size := 0
	for _, row := range listing.Models {
		if row.Name != model && row.Model != model {
			continue
		}
		if row.Context < 0 || row.Context > 1<<40 {
			return 0, faults.Errorf(diagcatalog.DiscoveryInvalidRunningModelContext)
		}
		if size != 0 && size != row.Context {
			return 0, faults.Errorf(diagcatalog.DiscoveryAmbiguousRunningModelContext)
		}
		size = row.Context
	}
	return size, nil
}

func (c *Client) liteLLMLimits(ctx context.Context, model string) (connection.ModelInfo, error) {
	info := connection.ModelInfo{ID: model}
	var listing struct {
		Data []struct {
			Name string `json:"model_name"`
			Info struct {
				Input  int   `json:"max_input_tokens"`
				Vision *bool `json:"supports_vision"`
				Output int   `json:"max_output_tokens"`
			} `json:"model_info"`
		} `json:"data"`
	}
	if err := readMetadata(ctx, c, c.serverRoot()+"/model/info", &listing); err != nil {
		return info, err
	}
	if listing.Data == nil || len(listing.Data) > 10000 {
		return info, faults.Errorf(diagcatalog.DiscoveryInvalidDeploymentModelList)
	}
	matches := 0
	allVision, noVision := true, true
	unknownInput, unknownOutput := false, false
	for _, row := range listing.Data {
		if row.Name != model {
			continue
		}
		matches++
		allVision = allVision && row.Info.Vision != nil && *row.Info.Vision
		noVision = noVision && row.Info.Vision != nil && !*row.Info.Vision
		if row.Info.Input < 0 || row.Info.Output < 0 || row.Info.Input > 1<<40 || row.Info.Output > 1<<40 {
			return info, faults.Errorf(diagcatalog.DiscoveryInvalidDeploymentTokenLimits)
		}
		unknownInput = unknownInput || row.Info.Input == 0
		unknownOutput = unknownOutput || row.Info.Output == 0
		if info.MaxInput == 0 || row.Info.Input < info.MaxInput {
			info.MaxInput = row.Info.Input
		}
		if info.MaxOutput == 0 || row.Info.Output < info.MaxOutput {
			info.MaxOutput = row.Info.Output
		}
	}
	if matches == 0 {
		return info, faults.Errorf(diagcatalog.DiscoveryModelLimitsNotAdvertisedForSelectedAlias)
	}
	if allVision || noVision {
		info.ImageInput = connection.DeclaredImageInput(allVision, "/model/info.model_info.supports_vision")
	}
	if unknownInput {
		info.MaxInput = 0
	}
	// Only a limit shared by every eligible deployment can bound the alias.
	info.ContextWindow = info.MaxInput
	if unknownOutput {
		info.MaxOutput = 0
	}
	return info, nil
}

// LoadedWindow reads the current serving instance without loading a model.
// A successful lookup with no active instance intentionally returns zero.
func (c *Client) LoadedWindow(ctx context.Context, model string) (int, error) {
	if c.Connection.Kind == connection.Ollama {
		return c.ollamaContext(ctx, model)
	}
	var listing lmModelListing
	if err := transport.ReadStreamingMetadata(ctx, c.HTTP, http.MethodGet, c.serverRoot()+"/api/v1/models", nil, 16<<20, &listing); err != nil {
		return 0, err
	}
	_, window, err := listing.serving(model)
	return window, err
}
