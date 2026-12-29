// Purpose: Verify one connection preparation reuses a models response and refreshes on the next preparation.
// Pattern: HTTP integration test.
// Usage: go test ./internal/provider/setup -run TestPreparationMetadata.
// Related: internal/provider/setup/setup.go, internal/provider/discovery/client.go.
package setup

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/redaction"
)

func TestPreparationMetadataReadsCatalogOnce(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/models" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		calls.Add(1)
		fmt.Fprint(w, `{"data":[{"id":"sample","canonical_slug":"publisher/original","context_length":32768}]}`)
	}))
	t.Cleanup(server.Close)
	conn, err := connection.New(connection.OpenRouter, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	for want := int32(1); want <= 2; want++ {
		prepared, err := Prepare(context.Background(), conn, "", "sample", Defaults{}, connection.Selection{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		prepared.Client.Close()
		if calls.Load() != want {
			t.Fatalf("requests=%d, want %d; catalog was repeated or stale across preparations", calls.Load(), want)
		}
		if prepared.Selection.Details.ContextWindow != 32768 || prepared.Selection.Identity.Unavailable {
			t.Fatal("metadata projection lost")
		}
	}
}

func TestOpenAIWindowWithRestrictedCatalog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected inference during metadata lookup")
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	conn, err := connection.New(connection.OpenAI, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ configured, window int }{{0, 1_000_000}, {262144, 262144}} {
		defaults := Defaults{ContextLength: tc.configured}
		prepared, err := Prepare(t.Context(), conn, "fixture-key", "gpt-6.1-terra", defaults, connection.Selection{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		gen, release := prepared.Client.NewRunGenerator()
		p, err := gen.(interface {
			Prepare(context.Context, model.Request) (model.PreparedGeneration, error)
		}).Prepare(t.Context(), model.Request{ModelID: prepared.Selection.Model, Messages: []model.Message{{Role: "user", Content: "hello"}}})
		release()
		prepared.Client.Close()
		if err != nil || p.Budget.Window != tc.window || p.Budget.OutputTokens != 16_384 || prepared.Selection.Details.MaxOutput != 0 || prepared.Selection.Details.ContextWindow != 1_000_000 {
			t.Fatalf("configured=%d budget=%+v err=%v", tc.configured, p.Budget, err)
		}
	}
}

type testCredentials struct{ redaction.Registry }

func (*testCredentials) Get(context.Context, string, string) (string, error) { return "saved-key", nil }

func TestProviderEnvironment(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "")
	for _, tc := range []struct {
		kind connection.ProviderKind
		name string
	}{
		{connection.OpenAI, "OPENAI_API_KEY"}, {connection.OpenRouter, "OPENROUTER_API_KEY"},
		{connection.Claude, "CLAUDE_API_KEY"}, {connection.Claude, "ANTHROPIC_API_KEY"},
		{connection.Gemini, "GOOGLE_API_KEY"}, {connection.Gemini, "GEMINI_API_KEY"},
	} {
		key := "test-" + tc.name
		t.Setenv(tc.name, key)
		vault := new(testCredentials)
		c, err := connection.New(tc.kind, "")
		if err != nil {
			t.Fatal(err)
		}
		got, err := resolveCredential(t.Context(), c, "", vault)
		if err != nil || got != key || vault.Redact(key) == key || c.EnvironmentKey() != tc.name {
			t.Fatalf("%s: missing or unprotected provider key", tc.kind)
		}
		other, err := connection.New(tc.kind, "https://example.invalid/v1")
		if err != nil {
			t.Fatal(err)
		}
		if got, err = resolveCredential(t.Context(), other, "", vault); err != nil || got != "" {
			t.Fatal("provider key available to a custom endpoint")
		}
		c.CredentialRef = "saved"
		if got, err = resolveCredential(t.Context(), c, "", vault); err != nil || got != "saved-key" {
			t.Fatal("environment replaced stored credential")
		}
		if got, err = resolveCredential(t.Context(), c, "entered", vault); err != nil || got != "entered" || vault.Redact(got) == got {
			t.Fatal("explicit key did not take precedence")
		}
	}
}
