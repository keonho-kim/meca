// Purpose: Define the native local result shapes exposed to the model.
// Pattern: Catalog-owned output contracts.
// Usage: Definitions attaches these types to the corresponding tool inputs.
// Related: internal/tools/local/catalog/catalog.go, internal/tools/codemode/catalog.go.
package catalog

import toolapi "github.com/keonho-kim/meca/internal/agent/tool"

// The catalog owns the field names. Neither the prompt nor the compiler
// reconstructs them by parsing the other's display text.
func field(name, typ string) toolapi.ValueField { return toolapi.ValueField{Name: name, Type: typ} }

var (
	path      = field("path", "string")
	changed   = field("changed", "boolean")
	read      = toolapi.RecordShape(field("text", "string"), path).Page("string", `"ok"|"missing"|"binary"|"changed"|"not_file"`)
	list      = toolapi.RecordShape(field("entries", "DirectoryEntry[]"), path).Page("DirectoryEntry", `"ok"|"missing"|"changed"`)
	write     = toolapi.RecordShape(path, changed, field("lineCount", "number"), field("characters", "number")).Result()
	mkdir     = toolapi.RecordShape(path, changed).Result()
	skills    = toolapi.EntriesPage("SkillMatch")
	loaded    = toolapi.RecordShape(field("id", "string"), field("name", "string")).Result()
	reference = toolapi.RecordShape(field("text", "string"), field("mediaType", "string")).With(`{binary?:boolean;width?:number;height?:number}`).Page("string", "")
	fetch     = toolapi.RecordShape(field("text", "string"), field("untrusted", "boolean")).With(`{url?:string;title?:string}`).Page("string", "")
	kept      = toolapi.RecordShape(field("id", "string"), field("state", `"running"`), field("kept", "true")).Result()
)

var command, commandDeclaration = commandShape()

func commandShape() (toolapi.ResultShape, string) {
	streams := toolapi.RecordShape(field("id", "string"), field("stdout", "string"), field("stderr", "string"))
	done := toolapi.RecordShape(field("state", `"exited"|"interrupted"|"timeout"|"execution_failed"`), field("exitCode", "number"))
	const details = `{started?:boolean;blocking?:boolean;truncated?:boolean;outputUnavailable?:boolean;outputPending?:boolean;stdoutPath?:string;stderrPath?:string}`
	const active = `{state:"running"|"waiting";exitCode?:never}`
	return toolapi.ResultShape{Type: "ToolResult<CommandValue>", Access: streams.Access + " " + done.Access + " (on exit)"}, "type CommandValue=" + streams.Type + "&" + details + "&(" + active + "|" + done.Type + ");\n"
}

// The SDK decodes the content discriminator. Each server still owns the
// structured payload. The optional text view preserves the original blocks.
const mcpDeclaration = `type McpServer={id:string;name:string;scope:string};
type McpTool={name:string;description?:string;inputSchema:unknown;outputSchema?:unknown};
type McpContent=({type:"text";text:string}|{type:"image"|"audio"|"resource"|"resource_link"|"tool_use"|"tool_result";text?:never})&Record<string,unknown>;
type McpResource={uri:string;mimeType?:string}&({text:string;blob?:never}|{blob:string;text?:never});
type McpResult<A>=A extends "list"?Entries<McpServer>:
 A extends "tools/list"|"tools/search"?{tools:McpTool[];alternatives?:McpTool[];narrowQuery?:boolean;partialMatch?:boolean;nextCursor?:string}:
 A extends "tools/call"?{reused?:true;resultType?:string;text?:string;content:McpContent[];structuredContent?:unknown;isError?:boolean}:
 A extends "resources/list"?{resources:unknown[];nextCursor?:string}:
 A extends "prompts/list"?{prompts:unknown[];nextCursor?:string}:
 A extends "resources/read"?{text?:string;contents:McpResource[]}:
 A extends "prompts/get"?{messages:unknown[]}:Record<string,unknown>;
`

func resultShape(name string) toolapi.ResultShape {
	switch name {
	case "search_project":
		return toolapi.RecordShape(field("entries", "{path:string;line:number;text:string}[]"), field("truncated", "boolean")).Result()
	case "read_file":
		return read
	case "list_directory":
		return list
	case "mcp":
		return toolapi.ResultShape{Type: `ToolResult<McpResult<A["action"]>>`, Access: "value.text? (one text block), value.content[] (tools/call), value.contents[] (resources/read), value.tools[] (tools/search, tools/list), value.entries[] (list)"}
	case "search_skills":
		return skills
	case "load_skill":
		return loaded
	case "read_skill_file":
		return reference
	case "execute_command", "wait_command", "cancel_command":
		return command
	case "keep_command":
		return kept
	case "list_command_runs":
		return toolapi.ResultShape{Type: "ToolResult<Record<string,{command:string;state:string;kept?:boolean;exitCode?:number}>>"}
	case "view_image":
		return toolapi.ResultShape{Type: "never"}
	case "write_file", "patch_file":
		return write
	case "create_directory":
		return mkdir
	case toolapi.BrowserAction:
		return toolapi.ResultShape{Type: "ToolResult<{url?:string;text?:string;reused?:boolean;untrusted?:boolean}>"}
	case toolapi.BrowserInspect:
		return toolapi.ResultShape{Type: "Page<{url?:string;text?:string;untrusted?:boolean;unchanged?:boolean},string>"}
	case toolapi.WebFetch:
		return fetch
	}
	return toolapi.ResultShape{Type: "ToolResult<Record<string,unknown>>"}
}
