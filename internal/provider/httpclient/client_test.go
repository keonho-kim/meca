// Purpose: Exercise known provider HTTP APIs using local mocks without an LLM.
// Pattern: HTTP contract tests.
// Usage: go test ./internal/provider/httpclient.
// Related: internal/provider/discovery/client.go, internal/provider/protocol/stream.go, internal/agent/model/model.go.

package httpclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	modelconn "github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/discovery"
)

func mockClient(t *testing.T, kind modelconn.ProviderKind, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	connection, err := modelconn.New(kind, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(connection, "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return client
}

func bufferedClient(t *testing.T, kind modelconn.ProviderKind, handler http.HandlerFunc) *Client {
	t.Helper()
	connection, err := modelconn.New(kind, "http://127.0.0.1:1234")
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(connection, "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	client.transport.HTTP.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Body != nil {
			defer r.Body.Close()
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, r)
		return recorder.Result(), nil
	})
	return client
}

func TestListModelsProviderContracts(t *testing.T) {
	for _, test := range []struct {
		kind     modelconn.ProviderKind
		path     string
		response string
	}{
		{modelconn.Ollama, "/api/tags", `{"models":[{"name":"z-model"},{"name":"a-model"}]}`},
		{modelconn.VLLM, "/v1/models", `{"data":[{"id":"z-model"},{"id":"a-model"}]}`},
		{modelconn.LiteLLM, "/v1/models", `{"data":[{"id":"z-model"},{"id":"a-model"}]}`},
		{modelconn.SGLang, "/v1/models", `{"data":[{"id":"z-model"},{"id":"a-model"}]}`},
		{modelconn.LMStudio, "/api/v1/models", `{"models":[{"type":"llm","key":"z-model"},{"type":"embedding","key":"embedding"},{"type":"llm","key":"a-model"}]}`},
		{modelconn.OpenRouter, "/api/v1/models", `{"data":[{"id":"a-model","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":["tools"]},{"id":"z-model","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":["tools"]}]}`},
		{modelconn.OpenAI, "/v1/models", `{"data":[{"id":"z-model"},{"id":"a-model"}]}`},
		{modelconn.Claude, "/v1/models", `{"data":[{"id":"z-model"},{"id":"a-model"}]}`},
		{modelconn.Gemini, "/v1beta/models", `{"models":[{"name":"models/z-model","supportedGenerationMethods":["generateContent"]},{"name":"models/a-model","supportedGenerationMethods":["generateContent"]}]}`},
	} {
		t.Run(string(test.kind), func(t *testing.T) {
			client := mockClient(t, test.kind, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != test.path {
					t.Errorf("path = %s", r.URL.Path)
				}
				header, value := "Authorization", "Bearer test-secret"
				if test.kind == modelconn.Claude {
					header, value = "x-api-key", "test-secret"
				}
				if test.kind == modelconn.Gemini {
					header, value = "x-goog-api-key", "test-secret"
				}
				if r.Header.Get(header) != value {
					t.Error("missing authentication")
				}
				fmt.Fprint(w, test.response)
			})
			models, err := catalogFor(client).ListModels(context.Background())
			if err != nil || len(models) != 2 || models[0].ID != "a-model" || models[1].ID != "z-model" {
				t.Fatalf("models = %+v, %v", models, err)
			}
		})
	}
}

func TestMalformedNativeCallsAreRejected(t *testing.T) {
	client := mockClient(t, modelconn.VLLM, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if _, exists := body["tools"]; exists {
			t.Error("native tool schema sent")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"function\":{\"name\":\"inspect_fixture\",\"arguments\":\"{}\"}}]}}]}\n\n")
	})
	err := client.Generate(context.Background(), modelapi.Request{ModelID: "chosen-model", MaxOutput: 128, Messages: []modelapi.Message{{Role: "user", Content: "inspect"}}}, func(modelapi.Event) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "invalid tool call") {
		t.Fatalf("unexpected native call: %v", err)
	}
}

func TestOllamaStreamAndSequentialCapabilityProbe(t *testing.T) {
	client := mockClient(t, modelconn.Ollama, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ps" {
			fmt.Fprint(w, `{"models":[]}`)
			return
		}
		if r.URL.Path == "/api/show" {
			fmt.Fprint(w, `{"thinking":{"values":[true,false]}}`)
			return
		}
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %s", r.URL.Path)
		}
		var body struct {
			Messages []modelapi.Message `json:"messages"`
			Tools    json.RawMessage    `json:"tools"`
			Think    *bool              `json:"think"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if len(body.Tools) != 0 {
			t.Error("native schemas were sent")
		}
		reply := "Hello!"
		w.Header().Set("Content-Type", "application/x-ndjson")
		thinking := ""
		if body.Think != nil && *body.Think {
			thinking = "brief"
		}
		encoded, err := json.Marshal(map[string]any{"message": map[string]string{"content": reply, "thinking": thinking}, "done": false})
		if err != nil {
			t.Error(err)
			return
		}
		fmt.Fprintln(w, string(encoded))
		fmt.Fprintln(w, `{"message":{"content":""},"done":true,"prompt_eval_count":12,"eval_count":5}`)
	})
	caps, err := diagnose(client, context.Background(), "model")
	if err != nil || !caps.Chat || !caps.Streaming {
		t.Fatalf("capabilities = %+v %v", caps, err)
	}
}

func TestGenerateStopsOnConsumerErrorAndRejectsTruncatedStreams(t *testing.T) {
	client := mockClient(t, modelconn.OpenRouter, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"hello"}}]}`)
		fmt.Fprintln(w)
	})
	request := modelapi.Request{ModelID: "model", MaxOutput: 128, Messages: []modelapi.Message{{Role: "user", Content: "hello"}}}
	stop := errors.New("consumer stopped")
	err := client.Generate(context.Background(), request, func(modelapi.Event) error { return stop })
	if !errors.Is(err, stop) {
		t.Fatalf("consumer error = %v", err)
	}
	err = client.Generate(context.Background(), request, func(modelapi.Event) error { return nil })
	if err == nil {
		t.Fatal("truncated response reported success")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := client.Generate(ctx, request, func(modelapi.Event) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
}

func TestProviderErrorsDoNotExposeAuthentication(t *testing.T) {
	client := mockClient(t, modelconn.VLLM, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, "your credential is test-secret")
	})
	_, err := catalogFor(client).ListModels(context.Background())
	if err == nil || strings.Contains(err.Error(), "test-secret") {
		t.Fatalf("unsafe error: %v", err)
	}
}

func TestSingleJSONResponseDoesNotClaimStreamingOrTools(t *testing.T) {
	client := mockClient(t, modelconn.OpenRouter, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}]}`)
	})
	capabilities, err := diagnose(client, context.Background(), "model")
	if err != nil || !capabilities.Chat || capabilities.Streaming {
		t.Fatalf("capabilities = %+v, %v", capabilities, err)
	}
}

func TestUnslothStudio(t *testing.T) {
	const id = "org/model:Q4_K_M"
	client := mockClient(t, modelconn.UnslothStudio, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Error("missing Studio credential")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			fmt.Fprintf(w, `{"data":[{"id":%q,"context_length":32768,"max_context_length":65536},{"id":"unloaded","max_context_length":8192}]}`, id)
		case "POST /v1/chat/completions":
			var body struct {
				Model  string
				Stream bool
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != id || !body.Stream {
				t.Error("invalid generation request", err)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"analysis"}}]}

data: {"choices":[{"index":0,"delta":{"content":"answer"},"finish_reason":"stop"}]}

data: [DONE]

`)
		default:
			t.Error("unexpected route", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	catalog := discovery.Client{Connection: client.connection, HTTP: client.transport}
	models, err := catalog.ListModels(t.Context())
	if err != nil || len(models) != 2 || models[0].ID != id || models[0].ContextWindow != 32768 || models[1].ContextWindow != 8192 {
		t.Fatal(models, err)
	}
	var output, thinking string
	err = client.Generate(t.Context(), modelapi.Request{ModelID: id, MaxOutput: 128, Messages: []modelapi.Message{{Role: "user", Content: "hi"}}}, func(e modelapi.Event) error {
		output += e.Delta
		thinking += e.Thinking
		return nil
	})
	if err != nil || thinking != "analysis" || output != "answer" {
		t.Fatal(output, thinking, err)
	}
}
