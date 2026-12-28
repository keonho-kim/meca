// Purpose: Read lmstudio model context and native reasoning metadata.
// Pattern: Metadata adapter.
// Usage: PrepareModel dispatches this provider metadata query.
// Related: internal/provider/discovery/model_settings.go.
package discovery

import (
	"context"
	"encoding/json"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func (c *Client) prepareLmstudio(ctx context.Context, model string) (connection.ModelInfo, error) {
	info := connection.ModelInfo{ID: model}

	var listing lmModelListing
	if err := readMetadata(ctx, c, c.serverRoot()+"/api/v1/models", &listing); err != nil {
		return info, err
	}
	index, window, err := listing.serving(model)
	if err != nil {
		return info, err
	}
	info.ContextWindow = window
	row := &listing.Models[index]
	if row.Capabilities.Vision != nil {
		info.ImageInput = connection.DeclaredImageInput(*row.Capabilities.Vision, "/api/v1/models.capabilities.vision")
	}
	if row.Capabilities.Reasoning.Options != nil {
		control := &connection.Reasoning{}
		for _, raw := range row.Capabilities.Reasoning.Options {
			var value string
			if err := json.Unmarshal(raw, &value); err != nil {
				return info, err
			}
			switch value {
			case "off":
				control.Off = true
			case "on":
				control.On = true
			case "low", "medium", "high":
				control.Levels = append(control.Levels, value)
			default:
				return info, faults.Errorf(diagcatalog.DiscoveryUnsupportedLMStudioReasoningOption, value)
			}
		}
		if value := row.Capabilities.Reasoning.Default; value != "on" && value != "off" {
			control.Default = value
		} else {
			on := value == "on"
			control.DefaultOn = &on
		}
		info.Reasoning = control
	}
	return info, nil
}

// A model key may resolve to multiple instances. Use the smallest active
// window unless the request selects an instance by its exact ID.
func (listing *lmModelListing) serving(model string) (int, int, error) {
	if listing.Models == nil || len(listing.Models) > 10000 {
		return 0, 0, faults.Errorf(diagcatalog.DiscoveryInvalidNativeModelList)
	}
	matchIndex, window := -1, 0
	for i := range listing.Models {
		row := &listing.Models[i]
		if row.Type != "llm" {
			continue
		}
		match := row.Key == model
		contextWindow := 0
		for _, instance := range row.Instances {
			if instance.ID == model {
				match = true
				contextWindow = instance.Config.ContextLength
				break
			}
			if row.Key == model && instance.Config.ContextLength > 0 && (contextWindow == 0 || instance.Config.ContextLength < contextWindow) {
				contextWindow = instance.Config.ContextLength
			}
		}
		if !match {
			continue
		}
		if matchIndex >= 0 {
			return 0, 0, faults.Errorf(diagcatalog.DiscoveryLMStudioModelMustIdentifyExactlyOne)
		}
		matchIndex, window = i, contextWindow
	}
	if matchIndex < 0 {
		return 0, 0, faults.Errorf(diagcatalog.DiscoveryLMStudioModelMustIdentifyExactlyOne)
	}
	if window < 0 || window > 1<<40 {
		return 0, 0, faults.Errorf(diagcatalog.DiscoveryInvalidRunningModelContext)
	}
	return matchIndex, window, nil
}
