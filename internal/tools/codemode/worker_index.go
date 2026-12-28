// Purpose: Show delegated workers their action inputs without broadcasting full declarations.
// Pattern: Progressive disclosure from the live Code Mode contract.
// Usage: The child catalog emits inputs for local tasks. TS7 and exact lookup keep the complete surface.
// Related: internal/tools/codemode/actions.go, internal/tools/codemode/discovery.go.
package codemode

import "github.com/keonho-kim/meca/internal/agent/tool"

// MCP's compact entry carries its complete action inputs and output paths.
// External schemas and Team aliases still require their full declarations.
func canIndexActions(defs []tool.Definition) bool {
	for i := range defs {
		d := &defs[i]
		if d.Native && d.Name == "mcp" && d.ResultAccess != "" {
			continue
		}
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
	out.WriteString(`TS7. Use for await on pages. Types via tools.catalog. Identity: agent.name.
Share only granted refs. `)
	out.WriteString(askAction.help + " " + shareAction.help + "\n")
	for _, d := range c.Tools {
		writeInputTypes(out, d)
	}
	writeFunctions(out, c.Tools, "", true)
	c.Shared.writeChannel(out, workerInput)
	writeLookups(out, c.Shared, "", workerInput)
}
