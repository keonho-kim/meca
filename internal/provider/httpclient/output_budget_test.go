// Purpose: Verify automatic output is resolved before each provider wire encoding.
// Pattern: HTTP contract tests.
// Usage: go test ./internal/provider/httpclient -run TestAutomaticOutput.
// Related: internal/provider/httpclient/context.go, internal/agent/model/output.go.
package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestAutomaticOutput(t *testing.T) {
	for _, kind := range []connection.ProviderKind{connection.Ollama, connection.LMStudio, connection.VLLM, connection.SGLang, connection.LiteLLM} {
		t.Run(string(kind), func(t *testing.T) {
			c := mockClient(t, kind, func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					MaxTokens int  `json:"max_tokens"`
					MaxOutput *int `json:"max_output_tokens"`
					Options   struct {
						Predict int `json:"num_predict"`
					} `json:"options"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				got := body.MaxTokens
				if kind == connection.Ollama {
					got = body.Options.Predict
				}
				if kind == connection.LMStudio {
					if body.MaxOutput != nil {
						t.Error("unloaded instance received an output cap")
					}
				} else if got != 16384 {
					t.Errorf("output=%d, want 16384", got)
				}
				switch kind {
				case connection.Ollama:
					fmt.Fprint(w, `{"message":{"content":"answer"},"done":true}`)
				case connection.LMStudio:
					fmt.Fprint(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"answer"}]}]}`)
				default:
					fmt.Fprint(w, `{"choices":[{"message":{"content":"answer"},"finish_reason":"stop"}]}`)
				}
			})
			var budget modelapi.InputBudget
			err := c.Generate(t.Context(), modelapi.Request{ModelID: "alias", Messages: []modelapi.Message{{Role: "user", Content: "hello"}}}, func(e modelapi.Event) error {
				if e.InputBudget != nil {
					budget = *e.InputBudget
				}
				return nil
			})
			if err != nil || budget.OutputTokens != 16384 || budget.OutputLimitOmitted != (kind == connection.LMStudio) {
				t.Fatalf("unexpected output budget: %+v, %v", budget, err)
			}
		})
	}
}

func TestOpenRouterOutputBudget(t *testing.T) {
	for _, tc := range []struct {
		name      string
		context   int
		percent   uint8
		budget    int
		wireLimit string
	}{
		{"automatic", 0, 0, 4096, ""},
		{"provider smaller", 16384, 0, 4096, ""},
		{"user smaller", 4096, 0, 2048, "2048"},
		{"summary", 0, 25, 2048, "2048"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := bufferedClient(t, connection.OpenRouter, func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					MaxTokens json.RawMessage `json:"max_tokens"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || string(body.MaxTokens) != tc.wireLimit {
					t.Errorf("max_tokens=%q, want %q: %v", body.MaxTokens, tc.wireLimit, err)
				}
				fmt.Fprint(w, `{"choices":[{"message":{"content":"answer"},"finish_reason":"stop"}]}`)
			})
			if err := c.BindModel(connection.ModelInfo{ID: "alias", ContextWindow: 8192}); err != nil {
				t.Fatal(err)
			}
			if err := c.SetContextLength(tc.context); err != nil {
				t.Fatal(err)
			}
			req := modelapi.Request{ModelID: "alias", OutputContextPercent: tc.percent, Messages: []modelapi.Message{{Role: "user", Content: "hello"}}}
			var budget modelapi.InputBudget
			err := c.Generate(t.Context(), req, func(e modelapi.Event) error {
				if e.InputBudget != nil {
					budget = *e.InputBudget
				}
				return nil
			})
			if err != nil || budget.OutputTokens != tc.budget || budget.OutputLimitOmitted != (tc.wireLimit == "") {
				t.Fatalf("budget=%+v, want %d locally and %q on wire: %v", budget, tc.budget, tc.wireLimit, err)
			}
		})
	}
}

func TestAutomaticOutputUsesTokenizerCapacity(t *testing.T) {
	c := mockClient(t, connection.VLLM, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tokenize" {
			fmt.Fprint(w, `{"count":100,"max_model_len":4096}`)
			return
		}
		var body struct {
			MaxTokens int `json:"max_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if body.MaxTokens != 3996 {
			t.Errorf("output=%d, want 3996", body.MaxTokens)
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"answer"},"finish_reason":"stop"}]}`)
	})
	if err := c.BindModel(connection.ModelInfo{ID: "alias", ContextWindow: 8192}); err != nil {
		t.Fatal(err)
	}
	if err := c.Generate(context.Background(), modelapi.Request{ModelID: "alias", Messages: []modelapi.Message{{Role: "user", Content: "hello"}}}, func(modelapi.Event) error { return nil }); err != nil {
		t.Fatal(err)
	}
}
