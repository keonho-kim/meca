// Purpose: Share native function schemas and call policy across request dialects.
// Pattern: Pure domain-to-wire conversion.
// Usage: Chat, Ollama and Responses request encoders share these declarations.
// Related: internal/provider/protocol/chat/request.go, internal/provider/protocol/responses/request.go.
package native

import toolapi "github.com/keonho-kim/meca/internal/agent/tool"

type Function struct {
	Strict      bool           `json:"strict,omitempty"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}
type Tool struct {
	Type     string   `json:"type"`
	Function Function `json:"function"`
}

func Tools(definitions []toolapi.Definition) []Tool {
	var tools []Tool
	for _, d := range definitions {
		tools = append(tools, Tool{Type: "function", Function: Function{Name: d.Name, Description: d.Description, Parameters: d.JSONSchema()}})
	}
	return tools
}

// Code Mode owns parallel operations and Swarm assignments within one script.
func SingleDecision(definitions []toolapi.Definition) bool {
	for i := range definitions {
		switch definitions[i].Name {
		case "codemode":
			return true
		}
	}
	return false
}

// Strict tools need a closed object with every property required.
func Strict(d toolapi.Definition) bool {
	if d.Name != "codemode" {
		return false
	}
	for _, p := range d.Parameters {
		if !p.Required || p.Kind != toolapi.Text && p.Kind != toolapi.Integer {
			return false
		}
	}
	return true
}

func RouterTools(definitions []toolapi.Definition) []Tool {
	tools := Tools(definitions)
	for i := range tools {
		tools[i].Function.Strict = Strict(definitions[i])
	}
	return tools
}
