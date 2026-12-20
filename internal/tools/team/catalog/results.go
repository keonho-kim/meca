// Purpose: Define the native team result shapes exposed to the model.
// Pattern: Catalog-owned output contracts.
// Usage: Definitions attaches these types to the corresponding tool inputs.
// Related: internal/tools/team/catalog/catalog.go, internal/tools/codemode/catalog.go.
package catalog

// Pending dependencies and departures end the script. Only immediate results are accessible here.
func resultType(name string) string {
	const domains = "{domain:string; work_ref?:number}[]"
	switch name {
	case "add_team_member":
		return "{status:string; member_name?:string; domain?:string; work_ref?:number; active?:number; reason?:string; invited_by?:string}"
	case "list_team_members":
		return "{items:{member_name:string; active:boolean; domain?:string; work_ref?:number; summary?:string; work?:{member_name:string; summary:string; paths:string[]|null; sequence:number; contract?:string; reply_to?:number; domains?:" + domains + "}}[]}"
	case "read_team_messages":
		return "{items:{sequence:number; from:string; text:string; observation?:boolean; final?:boolean; images?:unknown[]; note?:{reply_to?:number; reply_author?:string; mentions?:string[]; based_on?:number; work?:{paths:string[]|null; contract?:string; domains?:" + domains + "}}}[]}"
	case "set_work":
		return `{status:"acquired";member_name:string; paths:string[]|null; sequence:number; domains?:` + domains + `} | {status:"conflict";next:string;owner:string;paths:string[]|null;sequence:number} | {status:"failed";sequence:number}`
	case "finish_work":
		return `{status:"ready"|"failed";changed:boolean;sequence:number}`
	case "wait":
		return `{status:"ready"|"failed"|"notified";sequence:number} | {status:"unassigned"|"ambiguous"|"blocked";sequence?:number;candidates?:number[];next:string}`
	case "discuss":
		return "{sequence:number}"
	case "leave_team":
		return `{status:"report_required"; next:string}`
	}
	return "unknown"
}
