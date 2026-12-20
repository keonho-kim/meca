// Purpose: Define the native local result shapes exposed to the model.
// Pattern: Catalog-owned output contracts.
// Usage: Definitions attaches these types to the corresponding tool inputs.
// Related: internal/tools/local/catalog/catalog.go, internal/tools/codemode/catalog.go.
package catalog

import toolapi "github.com/keonho-kim/meca/internal/agent/tool"

const commandDeclaration = `type CommandResult={id:string;started?:boolean;stdout:string;stderr:string;truncated?:boolean;output_unavailable?:boolean;stdout_path?:string;stderr_path?:string} & ({status:"running"|"waiting";exit_code?:never}|{status:"exited"|"interrupted"|"timeout"|"execution_failed";exit_code:number});
`

func resultType(name string) string {
	const metadata = "{id:string; name:string; description:string; source:string; manual_only?:boolean; compatibility?:string; warnings?:string[]}"
	switch name {
	case "read_file":
		return `{path:string;status:"ok"|"missing"|"binary"|"changed"|"not_file";content:string}`
	case "list_directory":
		return `{status:"ok"|"missing"|"changed";items:{name:string;directory:boolean}[]}`
	case "mcp":
		return "{id:string;name:string;scope:string}[] | {tools?:unknown[];alternatives?:unknown[];partialMatch?:boolean;narrowQuery?:boolean;resources?:unknown[];prompts?:unknown[];nextCursor?:string;content?:unknown[];isError?:boolean;[key:string]:unknown}"
	case "search_skills":
		return "{items:{id:string;path:string;title:string;excerpt:string;manual_only?:boolean}[]}"
	case "load_skill":
		return metadata + " & {content:string}"
	case "read_skill_file":
		return "{media_type:string; content:string; binary?:boolean; width?:number; height?:number}"
	case "execute_command", "wait_command", "cancel_command":
		return "CommandResult"
	case "keep_command":
		return `{id:string;status:"running";kept:true}`
	case "list_command_runs":
		return "{items:{id:string; kept?:boolean; command:string; status:string; exit_code?:number}[]}"
	case "view_image":
		return "void"
	case "create_directory", "write_file", "edit_file":
		return "{path:string;changed:boolean}"
	case toolapi.BrowserAction, toolapi.BrowserInspect:
		return "{url?:string; content?:string; untrusted?:boolean; unchanged?:boolean}"
	case toolapi.WebFetch:
		return "{content:string; untrusted:boolean; url?:string; title?:string}"

	}
	return "unknown"
}
