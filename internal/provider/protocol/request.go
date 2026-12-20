// Purpose: Compose the selected typed API request without performing HTTP I/O.
// Pattern: Provider request adapter.
// Usage: Full encoding and replayable headers share the same dialect constructors.
// Related: internal/provider/protocol/chat/request.go, internal/provider/protocol/ollama/request.go, internal/provider/protocol/responses/request.go.
package protocol

import (
	"strings"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	modelconn "github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/protocol/chat"
	"github.com/keonho-kim/meca/internal/provider/protocol/native"
	"github.com/keonho-kim/meca/internal/provider/protocol/ollama"
	"github.com/keonho-kim/meca/internal/provider/protocol/responses"
)

func Encode(kind modelconn.ProviderKind, baseURL string, info *modelconn.ModelInfo, request modelapi.Request, messages []Message, controls Controls) (string, []byte, error) {
	var uncached *Encoder
	if kind == modelconn.Claude {
		endpoint, body, _, err := uncached.claudeRequest(baseURL, request, messages, controls)
		return endpoint, body, err
	}
	if kind == modelconn.Gemini {
		return uncached.geminiRequest(baseURL, request, messages, controls)
	}
	if modelconn.UsesResponses(kind) {
		input, err := responseInput(messages, freeform(kind, request.ModelID))
		if err != nil {
			return "", nil, err
		}
		body := responseHeader(kind, request, controls)
		body.Input = &input
		content, err := wireJSON.Marshal(body)
		return baseURL + "/responses", content, err
	}
	if kind == modelconn.Ollama {
		body := ollamaPayload(info, request, controls)
		body.Messages = &messages
		content, err := wireJSON.Marshal(body)
		return baseURL + "/chat", content, err
	}
	endpoint, body := chatPayload(kind, baseURL, request, controls)
	body.Messages = &messages
	content, err := wireJSON.Marshal(body)
	return endpoint, content, err
}

func toolPolicy(request modelapi.Request) (string, *bool) {
	if len(request.Tools) == 0 {
		return "", nil
	}
	return "auto", new(!native.SingleDecision(request.Tools))
}

func chatPayload(kind modelconn.ProviderKind, baseURL string, request modelapi.Request, controls Controls) (string, chat.Request[Message]) {
	body := chat.Request[Message]{Model: request.ModelID, Stream: true, Think: controls.Think, ChatTemplate: controls.Template, ReasoningEffort: controls.ReasoningEffort, Reasoning: controls.Reasoning, MaxTokens: request.MaxOutput, Temperature: request.Temperature}
	if kind == modelconn.OpenRouter {
		body.Tools = native.RouterTools(request.Tools)
	} else {
		body.Tools = native.Tools(request.Tools)
	}
	body.ToolChoice, body.ParallelCalls = toolPolicy(request)
	body.StreamOptions = &chat.StreamOptions{IncludeUsage: true, ContinuousUsage: kind == modelconn.VLLM || kind == modelconn.SGLang}
	return baseURL + "/chat/completions", body
}
func ollamaPayload(info *modelconn.ModelInfo, request modelapi.Request, controls Controls) ollama.Request[Message] {
	body := ollama.Request[Message]{Model: request.ModelID, Stream: true, Think: controls.Think, ChatTemplate: controls.Template, ReasoningEffort: controls.ReasoningEffort, Tools: native.Tools(request.Tools), Options: &ollama.Options{NumPredict: request.MaxOutput, Temperature: request.Temperature}}
	if info != nil {
		body.Options.NumCtx = info.ContextWindow
	}
	if controls.Reasoning != nil {
		body.Reasoning = controls.Reasoning
	}
	return body
}

// Only OpenAI models that accept custom Responses tools get raw code.
// Keep other model families and compatible servers on JSON functions.
func freeform(kind modelconn.ProviderKind, model string) bool {
	if kind != modelconn.OpenAI {
		return false
	}
	family, _, _ := strings.Cut(model, ".")
	return family == "gpt-5" || family == "gpt-6" || strings.HasPrefix(family, "gpt-5-") || strings.HasPrefix(family, "gpt-6-")
}

func responseHeader(kind modelconn.ProviderKind, request modelapi.Request, controls Controls) responses.Request {
	temperature := request.Temperature
	if kind == modelconn.OpenAI {
		temperature = nil
	}
	body := responses.Header(request.ModelID, request.MaxOutput, controls.ReasoningEffort, temperature, request.Tools)
	body.ToolChoice, body.Parallel = toolPolicy(request)
	if kind == modelconn.OpenAI {
		if !controls.OmitThinkingSummary {
			if body.Reasoning == nil {
				body.Reasoning = map[string]string{}
			}
			body.Reasoning["summary"] = "auto"
		}
		for i, tool := range body.Tools {
			if request.Tools[i].Name == "codemode" && freeform(kind, request.ModelID) {
				tool["type"] = "custom"
				tool["description"] = "Send raw TypeScript as input. No JSON wrapper or code fence.\n" + request.Tools[i].Description
				delete(tool, "parameters")
				continue
			}
			tool["strict"] = native.Strict(request.Tools[i])
		}
	}
	return body
}
