// Purpose: Share discovery and History input and result shapes across the script and model.
// Pattern: One schema with a compiler declaration and a qualified call index.
// Usage: The compiler needs real method overloads. The index shows the complete callable path.
// Related: internal/tools/codemode/compile.go, internal/tools/codemode/catalog.go.
package codemode

var lookups = [...]struct{ name, input, result string }{
	{"catalog", `{action:"search";query?:string}`, "ToolResult<Entries<SearchKey>>"},
	{"catalog", `{action:"describe";path:string}`, "ToolResult<TextValue>"},
	{"history", `{action:"list";query?:string;author?:string;cursor?:string}`, "Page<Entries<HistoryEntry>,HistoryEntry>"},
	{"history", `{action:"read";ref:string;cursor?:string}`, "Page<SavedValue,string|DirectoryEntry,string>"},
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
			out.WriteString(op.result)
			out.WriteString(">;\n")
		} else {
			writeCall(out, op.name, op.input, op.result, form)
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
