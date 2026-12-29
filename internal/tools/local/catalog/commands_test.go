// Purpose: Verify numeric wait arguments match the advertised native schema.
// Pattern: Tool input contract tests.
// Usage: go test ./internal/tools/local/catalog -run TestCommandWait.
// Related: internal/tools/local/catalog/commands.go, internal/agent/tool/json_schema.go.
package catalog

import (
	"encoding/json"
	"testing"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestCommandWaitArgument(t *testing.T) {
	for _, value := range []string{"0", "180", "86400", "-1", "1.5", "86401", "null", "\"180\""} {
		_, _, err := Parse(toolapi.Call{ID: "call", Name: "wait_command", Arguments: json.RawMessage("{\"command_id\":\"cmd_owned\",\"wait_seconds\":" + value + "}")})
		want := value == "0" || value == "180" || value == "86400"
		if (err == nil) != want {
			t.Fatalf("%s: %v", value, err)
		}
	}
	for _, definition := range AvailableDefinitions(Capabilities{Browser: true, WebFetch: true, Servers: "sample"}) {
		if definition.Name != "wait_command" {
			continue
		}
		body, err := json.Marshal(definition.JSONSchema())
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]struct {
				Type             string
				Minimum, Maximum *int
			}
		}
		if err := json.Unmarshal(body, &schema); err != nil {
			t.Fatal(err)
		}
		field := schema.Properties["wait_seconds"]
		if field.Type != "integer" || field.Minimum == nil || *field.Minimum != 0 || field.Maximum == nil || *field.Maximum != 86400 {
			t.Fatal(field)
		}
	}
}
