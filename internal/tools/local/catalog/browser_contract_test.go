// Purpose: Verify advertised browser inputs pass the same boundary used before execution.
// Pattern: Catalog-to-request contract tests.
// Usage: go test ./internal/tools/local/catalog -run 'TestBrowser|TestCatalogEnum'.
// Related: internal/tools/local/catalog/browser.go, internal/tools/browser/request.go.
package catalog

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/browser"
)

func TestBrowserFillRequiresExplicitValue(t *testing.T) {
	call := tool.Call{ID: "fill", Name: tool.BrowserAction, Arguments: json.RawMessage(`{"action":"fill","target":"#name"}`)}
	if _, _, err := Parse(call); err == nil {
		t.Fatal("missing value would clear the field")
	}
	call.Arguments = json.RawMessage(`{"action":"fill"}`)
	if _, _, err := Parse(call); err == nil || !strings.Contains(err.Error(), "target") || !strings.Contains(err.Error(), "value") {
		t.Fatal("missing target and value must be reported together", err)
	}
	call.Arguments = json.RawMessage(`{"action":"fill","target":"#name","value":""}`)
	if _, _, err := Parse(call); err != nil {
		t.Fatal(err)
	}
}

func TestWebFetchContinuationFeedback(t *testing.T) {
	call := tool.Call{ID: "page", Name: tool.WebFetch, Arguments: json.RawMessage(`{"cursor":"abc","url":"https://example.com","limit":3}`)}
	_, _, err := Parse(call)
	if err == nil || !strings.Contains(err.Error(), "url") || !strings.Contains(err.Error(), "limit") {
		t.Fatal("incomplete page correction", err)
	}
}

func TestBrowserScrollDirectionsReachRequestValidation(t *testing.T) {
	for _, direction := range []string{"up", "down", "left", "right"} {
		t.Run(direction, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{"action": "scroll", "direction": direction, "pixels": 500})
			if err != nil {
				t.Fatal(err)
			}
			_, input, err := Parse(tool.Call{ID: "scroll", Name: tool.BrowserAction, Arguments: body})
			if err != nil {
				t.Fatal(err)
			}
			if err := (browser.Request{Action: input.Action, Direction: input.Direction, Pixels: input.Pixels}).Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCatalogEnumValuesSatisfyTheirParameterContracts(t *testing.T) {
	var check func(string, []tool.Parameter)
	check = func(name string, parameters []tool.Parameter) {
		for _, parameter := range parameters {
			for _, value := range parameter.Values {
				body, err := json.Marshal(map[string]string{parameter.Name: value})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := tool.ValidateArguments(tool.Definition{Name: name, Parameters: []tool.Parameter{parameter}}, body); err != nil {
					t.Errorf("%s.%s advertises unusable value %q: %v", name, parameter.Name, value, err)
				}
			}
			check(name+"."+parameter.Name, parameter.Fields)
		}
	}
	for _, definition := range AvailableDefinitions(Capabilities{Browser: true, WebFetch: true, Servers: "sample"}) {
		check(definition.Name, definition.Parameters)
	}
}
