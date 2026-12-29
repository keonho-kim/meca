// Purpose: Validate explicit reasoning choices and encode provider-specific controls.
// Pattern: Provider wire adapter.
// Usage: Generation resolves ControlsFor before HTTP. An absent choice preserves the provider default.
// Related: internal/provider/connection/reasoning_options.go, internal/provider/protocol/chat/request.go.
package protocol

import (
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/protocol/chat"
)

type Controls struct {
	OmitThinkingSummary bool
	FunctionTools       bool
	Reasoning           *chat.Reasoning
	Think               any
	Template            map[string]any
	ReasoningEffort     string
}

func ControlsFor(kind connection.ProviderKind, info *connection.ModelInfo, request modelapi.Request) (Controls, error) {
	if info != nil && info.ID != request.ModelID {
		return Controls{}, faults.Errorf(diagcatalog.ProtocolRequestModelDiffersFromPreparedModel)
	}
	options := connection.ReasoningOptions(kind, info)
	controls, err := nativeControls(kind, &options, request)
	if info != nil && info.ThoughtSummary != nil && !*info.ThoughtSummary {
		controls.OmitThinkingSummary = true
	}
	return controls, err
}

// Only the OpenAI Responses adapter requests raw Code Mode input.
// A confirmed provider rejection switches both definitions and replay to JSON.
func (c Controls) customTools(kind connection.ProviderKind) bool {
	return kind == connection.OpenAI && !c.FunctionTools
}

func nativeControls(kind connection.ProviderKind, r *connection.Reasoning, request modelapi.Request) (Controls, error) {
	controls := Controls{}
	if err := r.CheckEffort(request.ReasoningEffort); err != nil {
		return controls, err
	}
	if request.Thinking == nil {
		if request.ReasoningEffort != "" {
			return controls, faults.Errorf(diagcatalog.ProtocolExplicitThinkingIsRequiredForEffort)
		}
		return controls, nil
	}
	on := *request.Thinking
	if !r.Supports(request.Thinking) {
		return controls, unsupportedThinking(kind, on)
	}
	switch kind {
	case connection.Gemini:
		// The Gemini encoder uses the original request and its thought summary policy.
	case connection.Claude:
		mode := "disabled"
		if on {
			mode = "adaptive"
			controls.ReasoningEffort = request.ReasoningEffort
		}
		controls.Think = map[string]string{"type": mode}
	case connection.VLLM, connection.SGLang:
		return templateControls(kind, request), nil
	case connection.OpenRouter:
		controls.Reasoning = &chat.Reasoning{Enabled: on}
		if on {
			controls.Reasoning.Effort = request.ReasoningEffort
		}
	default:
		return effortControls(kind, r, request), nil
	}
	return controls, nil
}

func unsupportedThinking(kind connection.ProviderKind, on bool) error {
	switch kind {
	case connection.Gemini, connection.VLLM, connection.SGLang:
		return faults.Errorf(diagcatalog.ProtocolThinkingChoiceIsUnavailableForThisConnection)
	case connection.Claude:
		return faults.Errorf(diagcatalog.ProtocolThinkingChoiceIsUnavailableForThisClaude)
	case connection.OpenRouter:
		return faults.Errorf(diagcatalog.ProtocolThinkingChoiceIsUnavailableForThisOpenRouter)
	}
	if on {
		return faults.Errorf(diagcatalog.ProtocolThisModelDoesNotAdvertiseThinkingON)
	}
	return faults.Errorf(diagcatalog.ProtocolThisModelDoesNotAdvertiseThinkingOFF)
}

func effortControls(kind connection.ProviderKind, r *connection.Reasoning, request modelapi.Request) Controls {
	var controls Controls
	if !*request.Thinking {
		if kind == connection.Ollama {
			controls.Think = false
		} else {
			controls.ReasoningEffort = "none"
		}
		return controls
	}
	level := request.ReasoningEffort
	if level == "" {
		level = r.Default
		if level == "" && !r.On {
			level = r.Levels[0]
		}
	}
	if kind == connection.Ollama {
		controls.Think = true
		if level != "" {
			controls.Think = level
		}
	} else {
		controls.ReasoningEffort = level
		// Responses uses the OpenAI effort vocabulary. Binary ON is probed using
		// medium; it does not expose additional strength choices in the menu.
		if level == "" {
			controls.ReasoningEffort = "medium"
		}
	}
	return controls
}

func templateControls(kind connection.ProviderKind, request modelapi.Request) Controls {
	on := *request.Thinking
	controls := Controls{Template: map[string]any{"enable_thinking": on, "thinking": on}}
	if on && request.ReasoningEffort != "" {
		if kind == connection.SGLang {
			controls.Template["reasoning_effort"] = request.ReasoningEffort
		} else {
			controls.ReasoningEffort = request.ReasoningEffort
		}
	}
	return controls
}
