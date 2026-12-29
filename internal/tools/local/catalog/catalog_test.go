// Purpose: Verify callers cannot mutate the shared tool catalog.
// Pattern: Registry ownership contract tests.
// Usage: go test ./internal/tools/local/catalog.
// Related: internal/tools/local/catalog/catalog.go, internal/tools/local/catalog/arguments.go.
package catalog

import (
	"encoding/json"
	"testing"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestCatalogDefinitionsDoNotExposePrivateSchema(t *testing.T) {
	before, err := json.Marshal(AvailableDefinitions(Capabilities{Browser: true, WebFetch: true, Servers: "sample"}))
	if err != nil {
		t.Fatal(err)
	}
	var mutate func([]toolapi.Parameter)
	mutate = func(parameters []toolapi.Parameter) {
		for i := range parameters {
			parameters[i].Name = "modified"
			for j := range parameters[i].Values {
				parameters[i].Values[j] = "modified"
			}
			mutate(parameters[i].Fields)
		}
	}
	for _, definition := range AvailableDefinitions(Capabilities{Browser: true, WebFetch: true, Servers: "sample"}) {
		mutate(definition.Parameters)
	}
	after, err := json.Marshal(AvailableDefinitions(Capabilities{Browser: true, WebFetch: true, Servers: "sample"}))
	if err != nil || string(before) != string(after) {
		t.Fatal("returned definitions exposed shared mutable schemas")
	}
	if _, _, err := Parse(toolapi.Call{ID: "call_catalog", Name: "patch_file", Arguments: json.RawMessage(`{"path":"a","diff":"@@\n-old\n+new"}`)}); err != nil {
		t.Fatal("a caller changed private argument validation:", err)
	}
}
