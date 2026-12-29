// Purpose: Own MCP method exposure, arguments, known result fields and read classification.
// Pattern: Static method catalog shared by settings, model calls and admission.
// Usage: The model, terminal and server project their own allowed operations.
// Related: internal/mcp/operations.go, internal/tools/local/catalog/mcp.go, internal/tools/mcptool/execute.go.
package mcp

import (
	"slices"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

type Method struct {
	Name   string
	access access
	Input  string
	Output []tool.ValueField
}

type access uint8

const (
	exclusive access = iota
	metadata
	read
)

const (
	GenericInput = "params?:Record<string,unknown>"
	inspectOnly  = ""
)

var toolMatches = []tool.ValueField{
	tool.Field("tools", "McpTool[]"), tool.Field("alternatives?", "McpTool[]"),
	tool.Field("narrowQuery?", "boolean"), tool.Field("partialMatch?", "boolean"), tool.Field("nextCursor?", "string"),
}

// An empty input hides a method from the model. An empty output means the
// server owns the payload schema. STDIO metadata can still start programs.
var methodsCatalog = []Method{
	{"tools/call", exclusive, "params:{name:string;arguments?:Record<string,unknown>};fresh?:boolean", []tool.ValueField{
		tool.Field("reused?", "true"), tool.Field("resultType?", "string"), tool.Field("text?", "string"),
		tool.Field("content", "McpContent[]"), tool.Field("structuredContent?", "unknown"), tool.Field("isError?", "boolean"),
	}},
	{"tools/search", metadata, "params:{query:string;cursor?:string}", toolMatches},
	{"tools/list", metadata, GenericInput, toolMatches},
	{"list", metadata, "server?:never", []tool.ValueField{tool.Field("entries", "McpServer[]")}},
	{"skills/list", metadata, GenericInput, nil},
	{"skills/get", read, GenericInput, nil},
	{"skills/read", read, GenericInput, nil},
	{"resources/list", metadata, GenericInput, []tool.ValueField{tool.Field("resources", "unknown[]"), tool.Field("nextCursor?", "string")}},
	{"resources/read", read, GenericInput, []tool.ValueField{tool.Field("text?", "string"), tool.Field("contents", "McpResource[]")}},
	{"resources/templates/list", metadata, GenericInput, nil},
	{"prompts/list", metadata, GenericInput, []tool.ValueField{tool.Field("prompts", "unknown[]"), tool.Field("nextCursor?", "string")}},
	{"prompts/get", read, GenericInput, []tool.ValueField{tool.Field("messages", "unknown[]")}},
	{"completion/complete", read, GenericInput, nil},
	{"events/list", exclusive, GenericInput, nil},
	{"events/poll", exclusive, GenericInput, nil},
	{"tasks/get", read, GenericInput, nil},
	{"tasks/update", exclusive, GenericInput, nil},
	{"tasks/cancel", exclusive, GenericInput, nil},
	{"tasks/list", read, GenericInput, nil},
	{"resources/subscribe", exclusive, inspectOnly, nil},
	{"resources/unsubscribe", exclusive, inspectOnly, nil},
	{"notifications", exclusive, inspectOnly, nil},
	{"server-card", exclusive, inspectOnly, nil},
	{"events/subscribe", exclusive, inspectOnly, nil},
	{"events/unsubscribe", exclusive, inspectOnly, nil},
}

func ModelMethods() []Method {
	var out []Method
	for _, m := range methodsCatalog {
		if m.Input != inspectOnly {
			m.Output = slices.Clone(m.Output)
			out = append(out, m)
		}
	}
	return out
}

func accessFor(action string) access {
	for _, m := range methodsCatalog {
		if m.Name == action {
			return m.access
		}
	}
	return exclusive
}

func IsRead(action string) bool { return accessFor(action) != exclusive }

func InspectorMethods() []string {
	out := []string{"tools/list"}
	for _, m := range methodsCatalog {
		if m.Name != "tools/list" && m.Name != "list" {
			out = append(out, m.Name)
		}
	}
	return out
}
