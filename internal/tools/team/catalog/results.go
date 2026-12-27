// Purpose: Define the native team result shapes exposed to the model.
// Pattern: Catalog-owned output contracts.
// Usage: Definitions attaches these types to the corresponding tool inputs.
// Related: internal/tools/team/catalog/catalog.go, internal/tools/codemode/catalog.go.
package catalog

import "github.com/keonho-kim/meca/internal/agent/tool"

var members = tool.EntriesPage("Member")
var messages = tool.EntriesPage("TeamMessage")

// Pending dependencies end the script. Only immediate results are accessible here.
func resultType(name string) string {
	switch name {
	case "add_team_member":
		return "ToolResult<{name?:string;domain?:string;workRef?:number;working?:number;reason?:string;invitedBy?:string},string>"
	case "set_work":
		return `ToolResult<{name:string;paths:string[]|null;sequence:number;domains?:WorkDomain[]},"acquired">|ToolResult<{next:string;owner:string;owned:string[]|null;paths:string[]|null;sequence:number},"conflict">|ToolResult<{sequence:number},"failed">`
	case "finish_work":
		return `ToolResult<{changed:boolean;sequence:number},"ready"|"failed">|ToolResult<{changed:false},"unassigned">`
	case "wait":
		return `ToolResult<{sequence:number},"ready"|"failed">|ToolResult<{sequence?:number},"notified"|"superseded">|ToolResult<{sequence?:number;candidates?:number[];next:string},"unassigned"|"ambiguous"|"blocked">`
	case "discuss":
		return "ToolResult<{sequence:number}>"

	}
	return "ToolResult<Record<string,unknown>>"
}

const teamTypes = `type TeamWork={paths:string[]|null;contract?:string;domains?:WorkDomain[]};
type Member={name:string;state?:"working"|"complete";domain?:string;workRef?:number;summary?:string;work?:TeamWork&{name:string;summary:string;sequence:number;replyTo?:number}};
type TeamMessage={sequence:number;from:string;text:string;replyTo?:number;to?:string[];forward?:number;forwardAuthor?:string;final?:boolean;work?:TeamWork};
`
