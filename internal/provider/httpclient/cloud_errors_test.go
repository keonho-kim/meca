// Purpose: Request visible thinking and stop repeated native safety, context and argument failures.
// Pattern: Local HTTP capability and terminal-state contract tests.
// Usage: go test ./internal/provider/httpclient -run TestCloud.
// Related: internal/provider/httpclient/request.go, internal/provider/transport/errors.go.
package httpclient

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestCloudRequestsVisibleThinkingAndObservesUnsupportedModels(t *testing.T) {
	for _, kind := range []connection.ProviderKind{connection.OpenAI, connection.Gemini} {
		t.Run(string(kind), func(t *testing.T) {
			var count atomic.Int32
			client := mockClient(t, kind, func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Reasoning  map[string]any
					Generation struct {
						Thinking map[string]any `json:"thinkingConfig"`
					} `json:"generationConfig"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				visible := body.Reasoning["summary"] == "auto"
				if kind == connection.Gemini {
					visible = body.Generation.Thinking["includeThoughts"] == true
				}
				request := count.Add(1)
				if request == 1 {
					if !visible {
						t.Error("visible thinking was not requested")
					}
					w.WriteHeader(http.StatusBadRequest)
					if kind == connection.OpenAI {
						fmt.Fprint(w, `{"error":{"code":"unsupported_parameter","param":"reasoning.summary","message":"reasoning.summary is not supported with this model"}}`)
					} else {
						fmt.Fprint(w, `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"Thinking is not supported for this model"}}`)
					}
					return
				}
				if visible {
					t.Error("unsupported summary option was replayed")
				}
				w.Header().Set("Content-Type", "application/json")
				writeProviderSuccess(w, kind, "answer")
			})
			for range 2 {
				if err := client.Generate(t.Context(), recoveryRequest(), func(modelapi.Event) error { return nil }); err != nil {
					t.Fatal(err)
				}
			}
			if count.Load() != 3 {
				t.Fatalf("capability result was not reused: %d", count.Load())
			}
		})
	}
}

func TestCloudHonorsDeclaredNoThinking(t *testing.T) {
	client := mockClient(t, connection.Gemini, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Config map[string]json.RawMessage `json:"generationConfig"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if _, exists := body.Config["thinkingConfig"]; exists {
			t.Error("thought summary requested from a declared unsupported model")
		}
		w.Header().Set("Content-Type", "application/json")
		writeProviderSuccess(w, connection.Gemini, "answer")
	})
	if err := client.BindModel(connection.ModelInfo{ID: "alias", ThoughtSummary: new(false)}); err != nil {
		t.Fatal(err)
	}
	if err := client.Generate(t.Context(), recoveryRequest(), func(modelapi.Event) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestCloudPermanentTerminalsDoNotRetry(t *testing.T) {
	for _, tc := range []struct {
		kind connection.ProviderKind
		body string
		sse  bool
	}{
		{connection.Claude, `{"type":"message","stop_reason":"model_context_window_exceeded","content":[],"usage":{"input_tokens":4,"output_tokens":2}}`, false},
		{connection.Claude, `{"type":"message","stop_reason":"refusal","content":[],"usage":{"input_tokens":4,"output_tokens":2}}`, false},
		{connection.Gemini, `{"promptFeedback":{"blockReason":"SAFETY"}}`, false},
		{connection.Gemini, `{"candidates":[{"finishReason":"SAFETY"}]}`, false},
		{connection.Gemini, `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"bad arguments"}}`, true},
	} {
		var count atomic.Int32
		client := mockClient(t, tc.kind, func(w http.ResponseWriter, r *http.Request) {
			count.Add(1)
			if tc.sse {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: "+tc.body+"\n\n")
			} else {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, tc.body)
			}
		})
		if err := client.Generate(t.Context(), recoveryRequest(), func(modelapi.Event) error { return nil }); err == nil {
			t.Error("terminal failure was ignored")
		}
		if count.Load() != 1 {
			t.Errorf("permanent terminal was submitted %d times", count.Load())
		}
	}
}

func TestOpenAICodeModeNegotiatesOnce(t *testing.T) {
	var count atomic.Int32
	client := mockClient(t, connection.OpenAI, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Tools []struct{ Type string } }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Tools) != 1 {
			t.Error("missing code tool")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if count.Add(1) == 1 {
			if body.Tools[0].Type != "custom" {
				t.Error("custom tool not offered to alias")
			}
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":{"code":"unsupported_value","param":"tools[0].type","message":"custom is unsupported"}}`)
			return
		}
		if body.Tools[0].Type != "function" {
			t.Error("rejected tool format reused")
		}
		writeProviderSuccess(w, connection.OpenAI, "answer")
	})
	req := recoveryRequest()
	req.Tools = []tool.Definition{{Name: "codemode", Parameters: []tool.Parameter{{Name: "code", Kind: tool.Text, Required: true}}}}
	gen, release := client.NewRunGenerator()
	defer release()
	for range 2 {
		if err := gen.Generate(t.Context(), req, func(modelapi.Event) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if count.Load() != 3 {
		t.Fatalf("requests %d", count.Load())
	}
}

func TestOpenAIModelSelectionAndEffort(t *testing.T) {
	const id = "gpt-6.1-terra"
	var sent atomic.Int32
	client := mockClient(t, connection.OpenAI, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"gpt-6.1-terra"}]}`)
			return
		}
		var body struct {
			Model     string
			Reasoning struct{ Effort string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != id || r.URL.Path != "/v1/responses" {
			t.Errorf("unexpected Responses request %s %q: %v", r.URL.Path, body.Model, err)
		}
		want := "max"
		if sent.Add(1) == 2 {
			want = "none"
		}
		if body.Reasoning.Effort != want {
			t.Errorf("effort=%q, want %q", body.Reasoning.Effort, want)
		}
		writeProviderSuccess(w, connection.OpenAI, "answer")
	})
	if _, err := prepareModel(client, t.Context(), id); err != nil {
		t.Fatal(err)
	}
	req := recoveryRequest()
	req.ModelID = id
	for _, effort := range []string{"max", ""} {
		req.Thinking, req.ReasoningEffort = new(effort != ""), effort
		if err := client.Generate(t.Context(), req, func(modelapi.Event) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if sent.Load() != 2 {
		t.Fatalf("sent %d requests", sent.Load())
	}
}

func TestGeminiModelSelectionAndEffort(t *testing.T) {
	const id = "gemini-4-neon"
	client := mockClient(t, connection.Gemini, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"name":"models/gemini-4-neon","thinking":true,"supportedGenerationMethods":["generateContent"]}`)
			return
		}
		var body struct {
			Config struct {
				Thinking struct {
					Level   string `json:"thinkingLevel"`
					Include bool   `json:"includeThoughts"`
					Budget  *int   `json:"thinkingBudget"`
				} `json:"thinkingConfig"`
			} `json:"generationConfig"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if cfg := body.Config.Thinking; r.URL.Path != "/v1beta/models/gemini-4-neon:streamGenerateContent" || cfg.Level != "XHIGH" || !cfg.Include || cfg.Budget != nil {
			t.Errorf("unexpected Gemini request %s %+v", r.URL.Path, cfg)
		}
		writeProviderSuccess(w, connection.Gemini, "answer")
	})
	if _, err := prepareModel(client, t.Context(), id); err != nil {
		t.Fatal(err)
	}
	req := recoveryRequest()
	req.ModelID, req.Thinking, req.ReasoningEffort = id, new(true), "xhigh"
	if err := client.Generate(t.Context(), req, func(modelapi.Event) error { return nil }); err != nil {
		t.Fatal(err)
	}
}
