// Purpose: Check native model pagination, declared Claude controls and Gemini serving limits.
// Pattern: Local authenticated metadata contract tests.
// Usage: go test ./internal/provider/discovery -run TestCloud.
// Related: internal/provider/discovery/cloud.go, internal/provider/transport/transport.go.
package discovery

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/transport"
)

func TestCloudCatalogsAndSelectedMetadata(t *testing.T) {
	for _, kind := range []connection.ProviderKind{connection.Claude, connection.Gemini} {
		t.Run(string(kind), func(t *testing.T) {
			endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Has("key") {
					t.Error("API key appeared in query")
				}
				if kind == connection.Claude {
					if r.Header.Get("x-api-key") != "fixture-key" || r.Header.Get("anthropic-version") == "" {
						t.Error("Claude metadata authentication missing")
					}
					if r.URL.Path == "/v1/models/alias" {
						fmt.Fprint(w, `{"id":"resolved-id","max_input_tokens":200000,"max_tokens":16000,"capabilities":{"image_input":{"supported":true},"thinking":{"types":{"adaptive":{"supported":true},"disabled":{"supported":true}}},"effort":{"supported":true,"low":{"supported":true},"high":{"supported":true}}}}`)
						return
					}
					if r.URL.Query().Get("after_id") == "" {
						fmt.Fprint(w, `{"data":[{"id":"claude-sonnet-5-6"},{"id":"claude-sonnet-5"}],"has_more":true,"last_id":"claude-sonnet-5"}`)
					} else {
						fmt.Fprint(w, `{"data":[{"id":"claude-opus-5-6","max_input_tokens":1048576}],"has_more":false}`)
					}
				} else {
					if r.Header.Get("x-goog-api-key") != "fixture-key" {
						t.Error("Gemini metadata authentication missing")
					}
					if r.URL.Path == "/v1beta/models/alias" {
						fmt.Fprint(w, `{"name":"models/resolved-id","inputTokenLimit":1000000,"outputTokenLimit":64000,"thinking":false,"supportedGenerationMethods":["generateContent"]}`)
						return
					}
					if r.URL.Query().Get("pageToken") == "" {
						fmt.Fprint(w, `{"models":[{"name":"models/gemini-4-carbon","supportedGenerationMethods":["generateContent"]},{"name":"models/gemini-2.5-pro","supportedGenerationMethods":["generateContent"]},{"name":"models/gemini-4-live","supportedGenerationMethods":["bidiGenerateContent"]},{"name":"models/embedding","supportedGenerationMethods":["embedContent"]}],"nextPageToken":"next"}`)
					} else {
						fmt.Fprint(w, `{"models":[{"name":"models/gemini-4-neon","supportedGenerationMethods":["generateContent"]}]}`)
					}
				}
			}))
			defer endpoint.Close()
			conn, err := connection.New(kind, endpoint.URL)
			if err != nil {
				t.Fatal(err)
			}
			httpClient := transport.New("fixture-key", kind)
			defer httpClient.Close()
			client := Client{Connection: conn, HTTP: httpClient}
			first, second := "claude-opus-5-6", "claude-sonnet-5-6"
			if kind == connection.Gemini {
				first, second = "gemini-4-neon", "gemini-4-carbon"
			}
			models, err := client.ListModels(t.Context())
			if err != nil || len(models) != 2 || models[0].ID != first || models[1].ID != second {
				t.Fatal(models, err)
			}
			if kind == connection.Claude && (models[0].ContextWindow != 1_000_000 || models[1].ContextWindow != 1_000_000) {
				t.Fatal("Claude picker limits", models)
			}
			info, err := client.PrepareModel(t.Context(), "alias")
			if err != nil || info.ID != "alias" || info.ContextWindow == 0 || info.MaxOutput == 0 {
				t.Fatal(info, err)
			}
			switch kind {
			case connection.Claude:
				if info.ContextWindow != 200_000 || info.MaxOutput != 16_000 {
					t.Fatal("Claude alias limits", info)
				}
				if !info.ImageInput.Supported() || info.Reasoning == nil || !info.Reasoning.On || !info.Reasoning.Off || len(info.Reasoning.Levels) != 2 {
					t.Fatal("Claude declarations lost", info)
				}
			case connection.Gemini:
				if info.ThoughtSummary == nil || *info.ThoughtSummary {
					t.Fatal("Gemini thinking capability lost")
				}
			}
		})
	}
}

func TestCloudPaginationLoopIsRejected(t *testing.T) {
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"models":[],"nextPageToken":"repeated"}`)
	}))
	defer endpoint.Close()
	conn, err := connection.New(connection.Gemini, endpoint.URL)
	if err != nil {
		t.Fatal(err)
	}
	httpClient := transport.New("fixture", connection.Gemini)
	defer httpClient.Close()
	client := Client{Connection: conn, HTTP: httpClient}
	if _, err := client.ListModels(t.Context()); err == nil {
		t.Fatal("repeating provider cursor accepted")
	}
}

func TestOpenAIChatModels(t *testing.T) {
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"id":"gpt-4o"},{"id":"gpt-6-luna"},{"id":"gpt-6.1-terra"},{"id":"gpt-image-2"},{"id":"unknown"},{"id":"gpt-6.1-terra"}]}`)
	}))
	defer endpoint.Close()
	conn, err := connection.New(connection.OpenAI, endpoint.URL)
	if err != nil {
		t.Fatal(err)
	}
	httpClient := transport.New("fixture", connection.OpenAI)
	defer httpClient.Close()
	client := Client{Connection: conn, HTTP: httpClient}
	list, err := client.ListModels(t.Context())
	if err != nil || len(list) != 2 || list[0].ID != "gpt-6.1-terra" || list[1].ID != "gpt-6-luna" {
		t.Fatalf("unexpected selection %v: %v", list, err)
	}
	terra, err := client.PrepareModel(t.Context(), list[0].ID)
	if err != nil || terra.ContextWindow != 1_000_000 || terra.MaxOutput != 128_000 {
		t.Fatalf("lookup limits: %+v, %v", terra, err)
	}
	for _, id := range []string{"unknown", "unlisted"} {
		alias, err := client.PrepareModel(t.Context(), id)
		if err != nil || alias.ContextWindow != 1_000_000 || alias.MaxOutput != 0 {
			t.Fatalf("manual model limits: %+v, %v", alias, err)
		}
	}
}
