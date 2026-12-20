// Purpose: Define the native team result shapes exposed to the model.
// Pattern: Catalog-owned output contracts.
// Usage: Definitions attaches these types to the corresponding tool inputs.
// Related: internal/tools/team/catalog/catalog.go, internal/tools/codemode/catalog.go.
package catalog

// Pending dependencies and departures end the script. Only immediate results are accessible here.
func resultType(name string) string {
	switch name {
	case "add_team_member":
		return "ToolResult<{name?:string;domain?:string;workRef?:number;active?:number;reason?:string;invitedBy?:string},string>"
	case "list_team_members":
		return "Page<Entries<Member>,Member>"
	case "read_team_messages":
		return "Page<Entries<PublicNote>,PublicNote>"
	case "set_work":
		return `ToolResult<{name:string;paths:string[]|null;sequence:number;domains?:WorkDomain[]},"acquired">|ToolResult<{next:string;owner:string;owned:string[]|null;paths:string[]|null;sequence:number},"conflict">|ToolResult<{sequence:number},"failed">`
	case "finish_work":
		return `ToolResult<{changed:boolean;sequence:number},"ready"|"failed">`
	case "wait":
		return `ToolResult<{sequence:number},"ready"|"failed"|"notified">|ToolResult<{sequence?:number;candidates?:number[];next:string},"unassigned"|"ambiguous"|"blocked">`
	case "discuss":
		return "ToolResult<{sequence:number}>"
	case "leave_team":
		return `ToolResult<{next:string},"report_required">`
	}
	return "ToolResult<Record<string,unknown>>"
}

const memberTypes = `type Member={name:string;active:boolean;domain?:string;workRef?:number;summary?:string;work?:{name:string;summary:string;paths:string[]|null;sequence:number;contract?:string;replyTo?:number;domains?:WorkDomain[]}};
`
const noteTypes = `type PublicNote={sequence:number;from:string;text:string;observation?:boolean;final?:boolean;images?:unknown[];note?:{replyTo?:number;replyAuthor?:string;mentions?:string[];basedOn?:number;work?:{paths:string[]|null;contract?:string;domains?:WorkDomain[]}}};
`
