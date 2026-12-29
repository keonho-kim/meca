// Purpose: Select real native schemas for focused test executors.
// Pattern: Test fixture.
// Usage: Protocol, runner and tool tests restrict discovery to specific names.
// Related: internal/tools/local/catalog/catalog.go.
package catalogtest

import (
	"slices"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/local/catalog"
)

func Only(names ...string) []tool.Definition {
	defs := catalog.AvailableDefinitions(catalog.Capabilities{Desktop: true, Browser: true, WebFetch: true, Servers: "sample"})
	return slices.DeleteFunc(defs, func(d tool.Definition) bool { return !slices.Contains(names, d.Name) })
}
