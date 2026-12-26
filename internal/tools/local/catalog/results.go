// Purpose: Define the native local result shapes exposed to the model.
// Pattern: Catalog-owned output contracts.
// Usage: Definitions attaches these types to the corresponding tool inputs.
// Related: internal/tools/local/catalog/catalog.go, internal/tools/codemode/catalog.go.
package catalog

import toolapi "github.com/keonho-kim/meca/internal/agent/tool"

const commandResult = "ToolResult<CommandValue>"

const commandDeclaration = `type CommandValue={id:string;stdout:string;stderr:string;started?:boolean;blocking?:boolean;truncated?:boolean;outputUnavailable?:boolean;outputPending?:boolean;stdoutPath?:string;stderrPath?:string} & ({state:"running"|"waiting";exitCode?:never}|{state:"exited"|"interrupted"|"timeout"|"execution_failed";exitCode:number});
`

// MCP responses retain the SDK protocol fields. Server-specific content
// remains unknown until the script has checked the server's schema.
const mcpDeclaration = `type McpServer={id:string;name:string;scope:string};
type McpTool={name:string;description?:string;inputSchema:unknown;outputSchema?:unknown};
type McpResult<A>=A extends "list"?Entries<McpServer>:
 A extends "tools/list"|"tools/search"?{tools:McpTool[];alternatives?:McpTool[];narrowQuery?:boolean;partialMatch?:boolean;nextCursor?:string}:
 A extends "tools/call"?{content:unknown[];structuredContent?:unknown;isError?:boolean}:
 A extends "resources/list"?{resources:unknown[];nextCursor?:string}:
 A extends "prompts/list"?{prompts:unknown[];nextCursor?:string}:
 A extends "resources/read"?{contents:unknown[]}:
 A extends "prompts/get"?{messages:unknown[]}:Record<string,unknown>;
`

func resultType(name string) string {
	switch name {
	case "read_file":
		return `Page<TextValue & {path:string},string,"ok"|"missing"|"binary"|"changed"|"not_file">`
	case "list_directory":
		return `Page<Entries<DirectoryEntry> & {path:string},DirectoryEntry,"ok"|"missing"|"changed">`
	case "mcp":
		return `ToolResult<McpResult<A["action"]>>`
	case "search_skills":
		return "Page<Entries<SkillMatch>,SkillMatch>"
	case "load_skill":
		return `ToolResult<{id:string;name:string}>`
	case "read_skill_file":
		return `Page<TextValue & {mediaType:string;binary?:boolean;width?:number;height?:number},string>`
	case "execute_command", "wait_command", "cancel_command":
		return commandResult
	case "keep_command":
		return `ToolResult<{id:string;state:"running";kept:true}>`
	case "list_command_runs":
		return "ToolResult<Record<string,{command:string;state:string;kept?:boolean;exitCode?:number}>>"
	case "view_image":
		return "never"
	case "write_file", "patch_file":
		return "ToolResult<{path:string;changed:boolean;lineCount:number;characters:number}>"
	case "create_directory":
		return "ToolResult<{path:string;changed:boolean}>"
	case toolapi.BrowserAction:
		return "ToolResult<{url?:string;text?:string;reused?:boolean;untrusted?:boolean}>"
	case toolapi.BrowserInspect:
		return "Page<{url?:string;text?:string;untrusted?:boolean;unchanged?:boolean},string>"
	case toolapi.WebFetch:
		return "Page<TextValue & {untrusted:boolean;url?:string;title?:string},string>"
	}
	return "ToolResult<Record<string,unknown>>"
}
