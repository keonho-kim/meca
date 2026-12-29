// Purpose: Interpret the selected Ollama model and its capabilities.
// Pattern: Preparation-scoped provider metadata snapshot.
// Usage: Identity and preparation share one show response and separately consult the running context.
// Related: internal/provider/discovery/identify.go, internal/provider/discovery/serving_limits.go.
package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/identity"
	"github.com/keonho-kim/meca/internal/provider/transport"
)

type ollamaModel struct {
	Capabilities []string `json:"capabilities"`
	Details      struct {
		Family       string   `json:"family"`
		Families     []string `json:"families"`
		Parent       string   `json:"parent_model"`
		Parameters   string   `json:"parameter_size"`
		Quantization string   `json:"quantization_level"`
	} `json:"details"`
	ModelInfo   map[string]json.RawMessage `json:"model_info"`
	RemoteModel string                     `json:"remote_model"`
	Thinking    struct {
		Values  []json.RawMessage `json:"values"`
		Default json.RawMessage   `json:"default"`
	} `json:"thinking"`
	Manifests []struct {
		Digest   string
		Selected bool
	} `json:"manifests"`
}

func (c *Client) identifyOllama(ctx context.Context, model string) (identity.Report, error) {
	info, err := c.readOllama(ctx, model)
	var report identity.Report
	if err != nil {
		return report, err
	}

	report.Add("/api/show.details.family", "family", info.Details.Family)
	for _, family := range info.Details.Families {
		report.Add("/api/show.details.families", "family", family)
	}
	report.Add("/api/show.details.parent_model", "parent", info.Details.Parent)
	report.Add("/api/show.details.parameter_size", "parameters", info.Details.Parameters)
	report.Add("/api/show.details.quantization_level", "quantization", info.Details.Quantization)
	report.Add("/api/show.remote_model", "original", info.RemoteModel)
	for _, field := range []string{"general.architecture", "general.basename", "general.source.repo_url", "general.base_model.0.repo_url"} {
		var value string
		if json.Unmarshal(info.ModelInfo[field], &value) == nil {
			kind := "architecture"
			switch field {
			case "general.basename":
				kind = "label"
			case "general.source.repo_url":
				kind = "original"
			case "general.base_model.0.repo_url":
				kind = "parent"
			}
			report.Add("/api/show.model_info."+field, kind, value)
		}
	}
	for _, manifest := range info.Manifests {
		if manifest.Selected {
			report.Add("/api/show.manifests.digest", "digest", manifest.Digest)
		}
	}
	thinkingFacts(&report, "/api/show.thinking.values", info.Thinking.Values)
	return report, nil
}

func (c *Client) readOllama(ctx context.Context, model string) (ollamaModel, error) {
	if err := ctx.Err(); err != nil {
		return ollamaModel{}, err
	}
	if c.ollamaName == model && c.ollamaSnapshot != nil {
		return *c.ollamaSnapshot, nil
	}
	body, err := json.Marshal(map[string]string{"model": model})
	if err != nil {
		return ollamaModel{}, err
	}
	var value ollamaModel
	if err := transport.ReadMetadata(ctx, c.HTTP, http.MethodPost, c.url("show"), bytes.NewReader(body), 16*1024*1024, &value); err != nil {
		return value, err
	}
	c.ollamaName, c.ollamaSnapshot = model, &value
	return value, nil
}

func (c *Client) prepareOllama(ctx context.Context, model string) (connection.ModelInfo, error) {
	info := connection.ModelInfo{ID: model}

	row, err := c.readOllama(ctx, model)
	if err != nil {
		return info, err
	}

	if row.Capabilities != nil {
		vision := false
		for _, cap := range row.Capabilities {
			vision = vision || cap == "vision"
		}
		info.ImageInput = connection.DeclaredImageInput(vision, "/api/show.capabilities")
	}
	if row.Thinking.Values != nil {
		control := &connection.Reasoning{}
		for _, value := range row.Thinking.Values {
			switch string(value) {
			case "true":
				control.On = true
			case "false":
				control.Off = true
			default:
				var level string
				if err := json.Unmarshal(value, &level); err != nil {
					return info, faults.Errorf(diagcatalog.DiscoveryInvalidNativeReasoningValue, err)
				}
				control.Levels = append(control.Levels, level)
			}
		}
		if len(row.Thinking.Default) > 0 && row.Thinking.Default[0] == '"' {
			if err := json.Unmarshal(row.Thinking.Default, &control.Default); err != nil {
				return info, err
			}
		} else if string(row.Thinking.Default) == "true" || string(row.Thinking.Default) == "false" {
			on := string(row.Thinking.Default) == "true"
			control.DefaultOn = &on
		}
		info.Reasoning = control
	}
	contextWindow, err := c.ollamaContext(ctx, model)
	if err != nil {
		if ctx.Err() != nil {
			return info, ctx.Err()
		}
		info.Notice = "Running context unavailable: " + c.HTTP.FailureReason(err)
	} else {
		info.ContextWindow = contextWindow
	}

	return info, nil
}
