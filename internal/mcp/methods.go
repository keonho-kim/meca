// Purpose: Own MCP method exposure, arguments and read classification.
// Pattern: Static method catalog shared by settings, model calls and admission.
// Usage: The model, terminal and server project their own allowed operations.
// Related: internal/mcp/operations.go, internal/tools/local/catalog/mcp.go, internal/tools/mcptool/execute.go.
package mcp

type Method struct {
	Name   string
	access access
	Input  string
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

// Input describes the model-facing contract. An empty input hides the
// operation from the model. STDIO metadata can still start local programs.
var methodsCatalog = []Method{
	{"tools/call", exclusive, "params:{name:string;arguments?:Record<string,unknown>};fresh?:boolean"},
	{"tools/search", metadata, "params:{query:string;cursor?:string}"},
	{"tools/list", metadata, GenericInput},
	{"list", metadata, "server?:never"},
	{"skills/list", metadata, GenericInput},
	{"skills/get", read, GenericInput},
	{"skills/read", read, GenericInput},
	{"resources/list", metadata, GenericInput},
	{"resources/read", read, GenericInput},
	{"resources/templates/list", metadata, GenericInput},
	{"prompts/list", metadata, GenericInput},
	{"prompts/get", read, GenericInput},
	{"completion/complete", read, GenericInput},
	{"events/list", exclusive, GenericInput},
	{"events/poll", exclusive, GenericInput},
	{"tasks/get", read, GenericInput},
	{"tasks/update", exclusive, GenericInput},
	{"tasks/cancel", exclusive, GenericInput},
	{"tasks/list", read, GenericInput},
	{"resources/subscribe", exclusive, inspectOnly},
	{"resources/unsubscribe", exclusive, inspectOnly},
	{"notifications", exclusive, inspectOnly},
	{"server-card", exclusive, inspectOnly},
	{"events/subscribe", exclusive, inspectOnly},
	{"events/unsubscribe", exclusive, inspectOnly},
}

func ModelMethods() []Method {
	var out []Method
	for _, m := range methodsCatalog {
		if m.Input != inspectOnly {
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
