// Purpose: Verify configured context budgets respect discovered limits and preserve serving aliases.
// Pattern: HTTP request contract tests.
// Usage: go test ./internal/provider/httpclient -run TestConfiguredContext.
// Related: internal/provider/httpclient/context_budget.go, internal/provider/httpclient/context.go.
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

func TestConfiguredContextOllama(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		configured, reported, want int
	}{{"default", 0, 0, 0}, {"automatic", 0, 1_000_000, 1_000_000}, {"previous explicit budget", 262144, 1_000_000, 262144}, {"override", 8192, 0, 8192}, {"smaller server", 8192, 4096, 4096}, {"smaller config", 8192, 32768, 8192}} {
		t.Run(tc.name, func(t *testing.T) {
			c := mockClient(t, connection.Ollama, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/ps" {
					fmt.Fprintf(w, `{"models":[{"name":"Qwen-3.8-180B","context_length":%d}]}`, tc.reported)
					return
				}
				var body struct {
					Model   string
					Options struct {
						NumCtx int `json:"num_ctx"`
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body.Model != "Qwen-3.8-180B" || body.Options.NumCtx != tc.want {
					t.Errorf("body=%+v", body)
				}
				fmt.Fprint(w, `{"message":{"content":"answer"},"done":true}`)
			})
			if tc.configured > 0 {
				if err := c.SetContextLength(tc.configured); err != nil {
					t.Fatal(err)
				}
			}
			if tc.reported > 0 {
				if err := c.BindModel(connection.ModelInfo{ID: "Qwen-3.8-180B", ContextWindow: tc.reported}); err != nil {
					t.Fatal(err)
				}
			}
			request := modelapi.Request{ModelID: "Qwen-3.8-180B", MaxOutput: 100, Messages: []modelapi.Message{{Role: "user", Content: "hello"}}}
			if err := c.Generate(context.Background(), request, func(modelapi.Event) error { return nil }); err != nil {
				t.Fatal(err)
			}
			if c.modelInfo != nil && c.modelInfo.ContextWindow != tc.reported {
				t.Fatal("server metadata changed")
			}
		})
	}
}

func TestConfiguredContextVLLMReservation(t *testing.T) {
	for _, tc := range []struct {
		name                                    string
		catalog, server, configured, used, want int
	}{
		{"live tokenizer capacity", 8192, 4096, 0, 100, 3996},
		{"lower user setting", 2048, 2048, 1024, 1000, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := bufferedClient(t, connection.VLLM, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/tokenize" {
					fmt.Fprintf(w, `{"count":%d,"max_model_len":%d}`, tc.used, tc.server)
					return
				}
				var body struct {
					MaxTokens int `json:"max_tokens"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body.MaxTokens != tc.want {
					t.Errorf("output=%d want=%d", body.MaxTokens, tc.want)
				}
				fmt.Fprint(w, `{"choices":[{"message":{"content":"answer"},"finish_reason":"stop"}]}`)
			})
			if tc.configured != 0 {
				if err := c.SetContextLength(tc.configured); err != nil {
					t.Fatal(err)
				}
			}
			if err := c.BindModel(connection.ModelInfo{ID: "alias", ContextWindow: tc.catalog}); err != nil {
				t.Fatal(err)
			}
			if err := c.Generate(t.Context(), modelapi.Request{ModelID: "alias", MaxOutput: 0, Messages: []modelapi.Message{{Role: "user", Content: "hello"}}}, func(modelapi.Event) error { return nil }); err != nil {
				t.Fatal(err)
			}
		})
	}
}
