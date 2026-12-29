// Purpose: Define the native team result shapes exposed to the model.
// Pattern: Catalog-owned output contracts.
// Usage: The Team catalog pairs these values with their actions, including handoffs.
// Related: internal/tools/team/catalog/catalog.go, internal/tools/codemode/catalog.go.
package catalog

import "github.com/keonho-kim/meca/internal/agent/tool"

var (
	pendingRead = tool.RecordShape(tool.Field("text", "string"), tool.Field("path", "string"), tool.Field("owner", "string"), tool.Field("workRef", "number")).Page("string", `"pending"`)
	members     = tool.EntriesPage("Member").WithDeclaration(teamTypes)
	messages    = tool.EntriesPage("TeamMessage").WithDeclaration(teamTypes)
	seq         = tool.Field("sequence", "number")
	sequence    = tool.RecordShape(seq)
	paths       = tool.Field("paths", "string[]|null")
	name        = tool.Field("name", "string")
	next        = tool.Field("next", "string")
	sequenceRef = tool.Field("sequence?", "number")
	invite      = tool.RecordShape(tool.Field("name?", "string"), tool.Field("domain?", "string"), tool.Field("workRef?", "number"), tool.Field("working?", "number"), tool.Field("reason?", "string"), tool.Field("invitedBy?", "string")).Status("string")
	claim       = tool.RecordShape(name, paths, seq, tool.Field("domains?", "WorkDomain[]")).Status(`"acquired"`).
			Or(tool.RecordShape(next, tool.Field("owner", "string"), tool.Field("owned", "string[]|null"), paths, seq).Status(`"conflict"`)).
			Or(sequence.Status(`"failed"`))
	finish = tool.RecordShape(tool.Field("changed", "boolean"), seq).Status(`"ready"|"failed"`).
		Or(tool.RecordShape(tool.Field("changed", "false")).Status(`"unassigned"`))
	wait = sequence.Status(`"ready"|"failed"`).
		Or(tool.RecordShape(sequenceRef).Status(`"notified"|"superseded"`)).
		Or(tool.RecordShape(sequenceRef, tool.Field("candidates?", "number[]"), next).Status(`"unassigned"|"ambiguous"|"blocked"`))
)

const teamTypes = `type TeamWork={paths:string[]|null;contract?:string;domains?:WorkDomain[]};
type Member={name:string;state?:"working"|"complete";domain?:string;workRef?:number;summary?:string;work?:TeamWork&{name:string;summary:string;sequence:number;replyTo?:number}};
type TeamMessage={sequence:number;from:string;text:string;replyTo?:number;to?:string[];forward?:number;forwardAuthor?:string;final?:boolean;work?:TeamWork};
`
