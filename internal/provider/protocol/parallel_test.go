// Purpose: Verify provider tool selection and parallel call controls.
// Pattern: Wire contract tests.
// Usage: go test ./internal/provider/protocol -run TestParallel.
// Related: internal/provider/protocol/request.go, internal/provider/protocol/response_input.go.
package protocol

import (
	"encoding/json"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestParallelNativeRequests(t *testing.T) {
	for _, kind := range []connection.ProviderKind{connection.OpenRouter, connection.VLLM, connection.LMStudio, connection.Ollama} {
		t.Run(string(kind), func(t *testing.T) {
			_, body, err := Encode(kind, "http://localhost", nil, modelapi.Request{ModelID: "m", MaxOutput: 100, Tools: []toolapi.Definition{{Name: "inspect_fixture", Description: "Read", Parameters: []toolapi.Parameter{{Name: "path", Kind: toolapi.Text, Required: true, MaxBytes: 4096}}}}}, []Message{{Role: "user", Content: "read files"}}, Controls{})
			if err != nil {
				t.Fatal(err)
			}
			var wire struct {
				Parallel *bool `json:"parallel_tool_calls"`
			}
			if err := json.Unmarshal(body, &wire); err != nil {
				t.Fatal(err)
			}
			if kind == connection.Ollama {
				if wire.Parallel != nil {
					t.Fatal("unsupported Ollama field")
				}
			} else if wire.Parallel == nil || !*wire.Parallel {
				t.Fatalf("parallel calls disabled: %s", body)
			}
		})
	}
}

func TestParallelWorkUsesOneOptionalOuterCall(t *testing.T) {
	for _, def := range []toolapi.Definition{
		{Name: "delegate", Description: "Assign work", Parameters: []toolapi.Parameter{{
			Name: "tasks", Kind: toolapi.ObjectList, Required: true, Max: 4,
			Fields: []toolapi.Parameter{{Name: "objective", Kind: toolapi.Text, Required: true}},
		}}},
		{Name: "codemode", Description: "Run", Parameters: []toolapi.Parameter{
			{Name: "code", Kind: toolapi.Text, Required: true, MaxBytes: 4096},
		}},
	} {
		request := modelapi.Request{ModelID: "gpt-6-luna", MaxOutput: 100, Tools: []toolapi.Definition{def}}
		messages := []Message{{Role: "user", Content: "inspect"}}
		for _, kind := range []connection.ProviderKind{connection.OpenAI, connection.UnslothStudio, connection.LMStudio, connection.OpenRouter, connection.Claude} {
			t.Run(def.Name+"/"+string(kind), func(t *testing.T) {
				var encoder Encoder
				defer encoder.Clear()
				assertEncodedRequest(t, &encoder, kind, request, messages, Controls{})
				_, body, err := Encode(kind, "https://model.test", nil, request, messages, Controls{})
				if err != nil {
					t.Fatal(err)
				}
				var wire struct {
					Choice   json.RawMessage `json:"tool_choice"`
					Parallel *bool           `json:"parallel_tool_calls"`
				}
				if err := json.Unmarshal(body, &wire); err != nil {
					t.Fatal(err)
				}
				if kind == connection.Claude {
					var choice struct {
						Type    string
						Disable bool `json:"disable_parallel_tool_use"`
					}
					if json.Unmarshal(wire.Choice, &choice) != nil || choice.Type != "auto" || !choice.Disable {
						t.Fatal(string(body))
					}
				} else if string(wire.Choice) != `"auto"` || wire.Parallel == nil || *wire.Parallel {
					t.Fatal(string(body))
				}
			})
		}
	}
}

func TestStrictToolInputs(t *testing.T) {
	request := modelapi.Request{ModelID: "m", MaxOutput: 100, Tools: []toolapi.Definition{
		{Name: "codemode", Description: "Run", Parameters: []toolapi.Parameter{{Name: "code", Kind: toolapi.Text, Required: true, MaxBytes: 4096}}},
		{Name: "delegate", Description: "Assign", Parameters: []toolapi.Parameter{{Name: "tasks", Kind: toolapi.ObjectList, Required: true, Max: 4, Fields: []toolapi.Parameter{{Name: "mode", Kind: toolapi.Text, MaxBytes: 10}}}}},
	}}
	for _, kind := range []connection.ProviderKind{connection.OpenAI, connection.OpenRouter, connection.Claude, connection.VLLM} {
		_, body, err := Encode(kind, "http://localhost", nil, request, []Message{{Role: "user", Content: "inspect"}}, Controls{})
		if err != nil {
			t.Fatal(err)
		}
		var wire struct{ Tools []json.RawMessage }
		if err := json.Unmarshal(body, &wire); err != nil {
			t.Fatal(err)
		}
		cached, err := new(Encoder).EncodedTools(kind, request.Tools)
		if err != nil {
			t.Fatal(err)
		}
		var tools []json.RawMessage
		if err := json.Unmarshal(cached, &tools); err != nil {
			t.Fatal(err)
		}
		for _, set := range [][]json.RawMessage{wire.Tools, tools} {
			if len(set) != 2 {
				t.Fatalf("%s tools: %s", kind, set)
			}
			for i, raw := range set {
				var entry struct {
					Strict   bool
					Function struct{ Strict bool }
				}
				if err := json.Unmarshal(raw, &entry); err != nil {
					t.Fatal(err)
				}
				if (entry.Strict || entry.Function.Strict) != (i == 0 && kind != connection.VLLM) {
					t.Fatalf("unexpected strict input contract for %s: %s", kind, raw)
				}
			}
		}
	}
}
