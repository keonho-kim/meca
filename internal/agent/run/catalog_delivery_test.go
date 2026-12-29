// Purpose: Verify system instructions and executable tools survive provider encoding and peer changes.
// Pattern: Offline runtime-to-wire scenarios using a captured request.
// Usage: go test ./internal/agent/run -run 'TestCatalogDelivery|TestTeamCatalog'.
// Related: internal/agent/run/context_catalog.go, internal/provider/protocol/request.go.
package run

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	tool "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/protocol"
	local "github.com/keonho-kim/meca/internal/tools/local/catalog"
)

type catalogTools struct {
	*executor
	definitions []tool.Definition
}

func (c catalogTools) Definitions() []tool.Definition { return c.definitions }

func captureCatalog(t *testing.T, shared *SharedCatalog, browser, images bool) model.Request {
	t.Helper()
	g := &generator{replies: []string{"done"}}
	r := fixture(g, &executor{}, &journal{})
	templates := prompt.Defaults()
	templates.System = "fixture policy"
	r.Prompts, r.SharedCatalog, r.ImageInput = &templates, shared, images
	r.Tools = catalogTools{&executor{}, local.AvailableDefinitions(local.Capabilities{Browser: browser, WebFetch: false, Servers: "sample-server"})}
	if _, err := r.Run(t.Context(), "Inspect", emit); err != nil {
		t.Fatal(err)
	}
	request := g.requests[0]
	if len(request.Tools) != 1 || request.Tools[0].Name != "codemode" {
		t.Fatal("missing Code Mode entry")
	}
	return request
}

func wireDeclaration(value any, name string) map[string]any {
	switch value := value.(type) {
	case map[string]any:
		if value["name"] == name {
			return value
		}
		for _, key := range []string{"function", "functionDeclarations"} {
			if found := wireDeclaration(value[key], name); found != nil {
				return found
			}
		}
	case []any:
		for _, child := range value {
			if found := wireDeclaration(child, name); found != nil {
				return found
			}
		}
	}
	return nil
}

func wireSchema(declaration map[string]any) map[string]any {
	for _, key := range []string{"parameters", "input_schema", "parametersJsonSchema"} {
		if schema, ok := declaration[key].(map[string]any); ok {
			return schema
		}
	}
	return nil
}

func wireInstructions(body map[string]any) string {
	for _, key := range []string{"system", "systemInstruction"} {
		if value := body[key]; value != nil {
			encoded, _ := json.Marshal(value)
			return string(encoded)
		}
	}
	for _, key := range []string{"messages", "input"} {
		items, _ := body[key].([]any)
		for _, item := range items {
			message, _ := item.(map[string]any)
			if message["role"] == "system" {
				encoded, _ := json.Marshal(message["content"])
				return string(encoded)
			}
		}
	}
	return ""
}

func TestCatalogDelivery(t *testing.T) {
	request := captureCatalog(t, nil, true, true)
	code := request.Tools[0]
	for _, provider := range connection.Providers() {
		t.Run(string(provider.Kind), func(t *testing.T) {
			var encoder protocol.Encoder
			defer encoder.Clear()
			messages, err := encoder.Messages(t.Context(), provider.Kind, request.ModelID, request.Messages)
			if err != nil {
				t.Fatal(err)
			}
			_, body, err := encoder.Encode(provider.Kind, "https://provider.test", nil, request, messages, protocol.Controls{})
			if err != nil {
				t.Fatal(err)
			}
			var wire map[string]any
			if err := json.NewDecoder(body.Reader()).Decode(&wire); err != nil {
				t.Fatal(err)
			}
			def := wireDeclaration(wire["tools"], code.Name)
			description, _ := def["description"].(string)
			if !strings.Contains(code.Description, "sample-server") || !strings.HasSuffix(description, code.Description) || !strings.Contains(wireInstructions(wire), "fixture policy") {
				t.Fatal("provider lost the policy or changed the executable catalog")
			}
			if provider.Kind == connection.OpenAI {
				if def["type"] != "custom" || def["parameters"] != nil {
					t.Fatal("expected raw code input")
				}
				return
			}
			props, _ := wireSchema(def)["properties"].(map[string]any)
			input, _ := props["code"].(map[string]any)
			if input["type"] != "string" {
				t.Fatal("provider cannot accept code as text")
			}
		})
	}
}

func TestTeamCatalogRespectsPeerCapabilities(t *testing.T) {
	shared := new(SharedCatalog)
	for _, peer := range []struct{ browser, images bool }{{true, true}, {false, true}, {true, false}, {true, true}} {
		desc := captureCatalog(t, shared, peer.browser, peer.images).Tools[0].Description
		for name, allowed := range map[string]bool{`action:"image"`: peer.images, `action:"open"`: peer.browser, `action:"load"`: true} {
			if strings.Contains(desc, name) != allowed {
				t.Fatalf("%s available=%v for peer %+v", name, !allowed, peer)
			}
		}
	}
}
