// Purpose: Share discovery and History input and result shapes across the script and model.
// Pattern: One schema with a compiler declaration and a qualified call index.
// Usage: The compiler needs real method overloads. The index shows the complete callable path.
// Related: internal/tools/codemode/compile.go, internal/tools/codemode/catalog.go.
package codemode

import "github.com/keonho-kim/meca/internal/agent/tool"

var lookups = [...]struct {
	name, input, help string
	result            tool.ResultShape
}{
	{"catalog", `{action:"search";query?:string}`, "", tool.RecordShape(tool.ValueField{Name: "entries", Type: "SearchKey[]"}).Result()},
	{"catalog", `{action:"describe";path:string}`, "", tool.RecordShape(tool.ValueField{Name: "text", Type: "string"}).Result()},
	{"history", `{action:"list";query?:string;author?:string;cursor?:string}`, historyHelp, tool.EntriesPage("HistoryEntry")},
	{"history", `{action:"read";ref:string;cursor?:string}`, "", tool.ResultShape{Type: "Page<SavedValue,string|DirectoryEntry,string>", Access: "value (saved page)"}},
}

type signatureFormat uint8

const (
	compilerMethod signatureFormat = iota
	qualifiedCall
	workerInput
)

func writeLookups(out catalogWriter, role Role, only string, form signatureFormat) {
	for _, op := range lookups {
		if only != "" && op.name != only || op.name == "history" && !role.hasHistory() {
			continue
		}
		if form == compilerMethod {
			out.WriteString(op.name)
			out.WriteString("(args:")
			out.WriteString(op.input)
			out.WriteString("):Promise<")
			out.WriteString(op.result.Type)
			out.WriteString(">;\n")
		} else {
			if op.help != "" {
				out.WriteString("/** " + op.help + " */\n")
			}
			result := op.result.Type
			if only == "" {
				result = op.result.Access
			}
			writeCall(out, op.name, op.input, result, qualifiedCall)
		}
	}
}

func writeCall(out catalogWriter, name, input, result string, form signatureFormat) {
	out.WriteString("tools.")
	out.WriteString(name)
	out.WriteByte('(')
	out.WriteString(input)
	out.WriteByte(')')
	if form == qualifiedCall {
		out.WriteString(" → ")
		out.WriteString(result)
	}
	out.WriteByte('\n')
}
