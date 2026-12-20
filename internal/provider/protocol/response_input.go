// Purpose: Convert cache-owned conversation DTOs into ordered Responses input values.
// Pattern: Conversation-to-wire adapter.
// Usage: Whole requests and per-message cached encodings use the same conversion.
// Related: internal/provider/protocol/input.go, internal/provider/protocol/responses/request.go.
package protocol

import (
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

func responseInput(messages []Message, custom bool) ([]map[string]any, error) {
	var input []map[string]any
	for _, message := range messages {
		if len(message.continuation) > 0 {
			items, err := openAIHistory(message, custom)
			if err != nil {
				return nil, err
			}
			input = append(input, items...)
			continue
		}
		if message.Role == "tool" {
			kind := "function_call_output"
			if custom && message.ToolName == "codemode" {
				kind = "custom_tool_call_output"
			}
			input = append(input, map[string]any{"type": kind, "call_id": message.ToolCallID, "output": message.Content})
			continue
		}
		calls, err := message.functionCalls()
		if err != nil {
			return nil, err
		}
		if message.Content != "" || len(calls) == 0 {
			input = append(input, map[string]any{"role": message.Role, "content": responseContent(message)})
		}
		for _, call := range calls {
			item, err := responseCall(call, custom)
			if err != nil {
				return nil, err
			}
			input = append(input, item)
		}
	}
	return input, nil
}

func responseCall(call tool.Call, custom bool) (map[string]any, error) {
	if custom && call.Name == "codemode" {
		var input struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(call.Arguments, &input); err != nil {
			return nil, err
		}
		return map[string]any{"type": "custom_tool_call", "name": call.Name, "call_id": call.ID, "input": input.Code}, nil
	}
	return map[string]any{"type": "function_call", "call_id": call.ID, "name": call.Name, "arguments": string(call.Arguments)}, nil
}
