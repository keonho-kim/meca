// Purpose: Share discovery and History input and result shapes across the script and model.
// Pattern: One schema with a compiler declaration and a qualified call index.
// Usage: Catalog.actions includes the lookups available to the active role.
// Related: internal/tools/codemode/compile.go, internal/tools/codemode/catalog.go.
package codemode

import "github.com/keonho-kim/meca/internal/agent/tool"

// Saved observations vary by source. Preserve typed access to known
// properties and leave additional source-specific properties unknown.
var savedValue = tool.RecordShape(
	tool.Field("text?", "string"), tool.Field("entries?", "unknown[]"), tool.Field("path?", "string"),
	tool.Field("changed?", "boolean"), tool.Field("lineCount?", "number"), tool.Field("characters?", "number"),
	tool.Field("stdout?", "string"), tool.Field("stderr?", "string"), tool.Field("state?", "string"), tool.Field("exitCode?", "number"),
)

var workerResultTypes = resultTypes + pageTypes + `type HistoryEntry={ref:string;tool:string;action?:string;title?:string;target?:string;author?:string;task?:number;status?:string;isReply?:boolean};
type SavedValue=` + savedValue.Type + " & Record<string,unknown>;\n"

// Script-local actions have no workspace executor. They still use the same
// argument, guidance and result projections as dispatched operations.
var lookups = [...]tool.Definition{
	{
		Name: "catalog", Native: true, ArgumentType: `{action:"search";query?:string}`,
		Detail:  "Discover tools by capability. Omit query to list available paths.",
		Returns: tool.RecordShape(tool.Field("entries", "SearchKey[]")).Result(),
	},
	{
		Name: "catalog", Native: true, ArgumentType: `{action:"describe";path:string}`,
		Description: "Full types by path or runtime.",
		Returns:     tool.RecordShape(tool.Field("text", "string")).Result(),
	},
	{
		Name: "history", Native: true, ArgumentType: `{action:"list";query?:string;author?:string;cursor?:string}`,
		Description: "Reuse visible evidence. Read a missing detail by ref. List if the ref is unknown.",
		Detail:      "Find sources and saved outputs by query or author.",
		Returns:     tool.RecordShape(tool.Field("entries", "HistoryEntry[]")).Page("HistoryEntry", ""),
	},
	{
		Name: "history", Native: true, ArgumentType: `{action:"read";ref:string;cursor?:string}`,
		Returns: tool.ValueShape{Type: "SavedValue", Fields: savedValue.Fields}.Page("string|DirectoryEntry", "string"),
	},
}
