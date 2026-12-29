// Purpose: Interpret LM Studio model listings for identity, loaded context and capabilities.
// Pattern: Provider-owned model and instance projection.
// Usage: Identification and preparation use the same alias and serving rules.
// Related: internal/provider/discovery/identify.go, internal/provider/discovery/serving_limits.go.
package discovery

import (
	"context"
	"encoding/json"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/identity"
)

type lmModelListing struct {
	Models []lmModel `json:"models"`
}

type lmModel struct {
	Key, Type, Publisher, Architecture string
	Display                            string                `json:"display_name"`
	Parameters                         string                `json:"params_string"`
	Quantization                       struct{ Name string } `json:"quantization"`
	Instances                          []struct {
		ID     string
		Config struct {
			ContextLength int `json:"context_length"`
		}
	} `json:"loaded_instances"`
	Capabilities struct {
		Vision    *bool `json:"vision"`
		Reasoning struct {
			Options []json.RawMessage `json:"allowed_options"`
			Default string            `json:"default"`
		} `json:"reasoning"`
	} `json:"capabilities"`
}

func (c *Client) identifyLMStudio(ctx context.Context, model string) (identity.Report, error) {
	var listing lmModelListing
	var report identity.Report
	if err := readMetadata(ctx, c, c.serverRoot()+"/api/v1/models", &listing); err != nil {
		return report, err
	}
	if !listing.valid() {
		report.Unavailable = true
		return report, nil
	}
	report.Unavailable = true
	for i := range listing.Models {
		row := &listing.Models[i]
		if _, matches := row.match(model); !matches {
			continue
		}
		report.Unavailable = false
		report.Add("/api/v1/models.key", "original", row.Key)
		report.Add("/api/v1/models.publisher", "publisher", row.Publisher)
		report.Add("/api/v1/models.display_name", "label", row.Display)
		report.Add("/api/v1/models.architecture", "architecture", row.Architecture)
		report.Add("/api/v1/models.params_string", "parameters", row.Parameters)
		report.Add("/api/v1/models.quantization.name", "quantization", row.Quantization.Name)
		thinkingFacts(&report, "/api/v1/models.capabilities.reasoning", row.Capabilities.Reasoning.Options)
	}
	return report, nil
}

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

// A serving limit requires a unique matching model.
func (listing *lmModelListing) serving(model string) (int, int, error) {
	if !listing.valid() {
		return 0, 0, faults.Errorf(diagcatalog.DiscoveryInvalidNativeModelList)
	}
	matchIndex, window := -1, 0
	for i := range listing.Models {
		row := &listing.Models[i]
		contextWindow, ok := row.match(model)
		if !ok {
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

// Exact loaded instance IDs take precedence. A key without a running instance
// still identifies a model, but has no known serving limit.
func (row *lmModel) match(model string) (int, bool) {
	if row.Type != "llm" {
		return 0, false
	}
	byKey := row.Key == model
	window := 0
	for _, instance := range row.Instances {
		size := instance.Config.ContextLength
		if instance.ID == model {
			return size, true
		}
		if byKey && size > 0 && (window == 0 || size < window) {
			window = size
		}
	}
	return window, byKey
}

func (listing *lmModelListing) valid() bool {
	return listing.Models != nil && len(listing.Models) <= 10000
}
