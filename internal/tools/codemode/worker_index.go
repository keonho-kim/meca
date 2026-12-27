// Purpose: Show delegated workers their action inputs without broadcasting full declarations.
// Pattern: Progressive disclosure from the live Code Mode contract.
// Usage: The child catalog emits inputs for local tasks. TS7 and exact lookup keep the complete surface.
// Related: internal/tools/codemode/actions.go, internal/tools/codemode/discovery.go.
package codemode

import "github.com/keonho-kim/meca/internal/agent/tool"

// Composite inputs, external schemas and Team aliases require their complete definitions.
func canIndexActions(defs []tool.Definition) bool {
	for i := range defs {
		d := &defs[i]
		if !d.Native || d.ArgumentType != "" && d.Name != tool.WebFetch {
			return false
		}
		if group := route(d).Group; group == "" || group == "team" {
			return false
		}
	}
	return true
}

func (c Catalog) writeWorkerIndex(out catalogWriter) {
	out.WriteString(`TS7 inputs below. Normal success has status "ok". Lists give value.entries. Text reads give value.text. File results include value.path. Pages support for await. Identity: agent.name.
Full types: const {value}=await tools.catalog({action:"describe",path:"tools.swarm"}); return value.text
Paths resolve from your assigned directory (process.cwd()). Status gives members by task. Share only granted refs. `)
	out.WriteString(askAction.help + " " + shareAction.help + "\n")
	for _, d := range c.Tools {
		writeInputTypes(out, d)
	}
	out.WriteString("declare const tools: {\n")
	out.WriteString(catalogSearch + "\n" + catalogDescribe + "\n" + historyList + "\n" + historyRead + "\n")
	for _, a := range c.Shared.actions() {
		out.WriteString("swarm(args:" + a.args + ")\n")
	}
	writeFunctions(out, c.Tools, "", true)
}
