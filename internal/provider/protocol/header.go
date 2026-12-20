// Purpose: Combine fresh controls and immutable schema fragments without copying schema bodies.
// Pattern: Provider wire adapter with replayable body segments.
// Usage: Encoder uses these helpers for small requests and cached conversation prefixes.
// Related: internal/provider/protocol/encoder.go, internal/provider/protocol/tool_snapshot.go.
package protocol

import (
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type requestHeader struct{ controls, tools []byte }

func (h requestHeader) appendTo(parts [][]byte, field string) ([][]byte, int) {
	parts = append(parts, h.controls[:len(h.controls)-1])
	size := len(h.controls) - 1
	if len(h.tools) > 0 {
		parts = append(parts, []byte(`,"tools":`), h.tools)
		size += len(`,"tools":`) + len(h.tools)
	}
	return append(parts, []byte(field)), size + len(field)
}

func (e *Encoder) header(kind connection.ProviderKind, baseURL string, info *connection.ModelInfo, request modelapi.Request, controls Controls) (string, requestHeader, error) {
	tools, err := e.EncodedTools(kind, request.Tools)
	if err != nil {
		return "", requestHeader{}, err
	}
	choice, parallel := toolPolicy(request)
	request.Tools = nil
	if connection.UsesResponses(kind) {
		base := responseHeader(kind, request, controls)
		base.ToolChoice, base.Parallel = choice, parallel
		body, err := wireJSON.Marshal(base)
		return baseURL + "/responses", requestHeader{controls: body, tools: tools}, err
	}
	if kind == connection.Ollama {
		base := ollamaPayload(info, request, controls)
		body, err := wireJSON.Marshal(base)
		return baseURL + "/chat", requestHeader{controls: body, tools: tools}, err
	}
	endpoint, base := chatPayload(kind, baseURL, request, controls)
	base.ToolChoice, base.ParallelCalls = choice, parallel
	body, err := wireJSON.Marshal(base)
	return endpoint, requestHeader{controls: body, tools: tools}, err
}

func (e *Encoder) encodeWhole(kind connection.ProviderKind, baseURL string, info *connection.ModelInfo, request modelapi.Request, messages []Message, controls Controls) (string, Body, error) {
	endpoint, header, err := e.header(kind, baseURL, info, request, controls)
	if err != nil {
		e.Clear()
		return "", Body{}, err
	}
	var content []byte
	field := `,"messages":`
	if connection.UsesResponses(kind) {
		field = `,"input":`
		values, convertErr := responseInput(messages, freeform(kind, request.ModelID))
		if convertErr != nil {
			e.Clear()
			return "", Body{}, convertErr
		}
		content, err = wireJSON.Marshal(values)
	} else {
		content, err = wireJSON.Marshal(messages)
	}
	if err != nil {
		e.Clear()
		return "", Body{}, err
	}
	parts, size := header.appendTo(make([][]byte, 0, 6), field)
	parts = append(parts, content, []byte("}"))
	return endpoint, Body{parts: parts, size: size + len(content) + 1}, nil
}
