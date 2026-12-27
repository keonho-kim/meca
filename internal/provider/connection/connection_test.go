// Purpose: Verify provider selection, defaults and credential scopes.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/provider/connection.
// Related: internal/provider/connection/connection.go, internal/storage/sqlite/selection.go, internal/provider/connection/catalog.go.
package connection

import (
	"testing"
)

func TestLiteLLMConnection(t *testing.T) {
	proxy, err := New(LiteLLM, "")
	if err != nil || proxy.Endpoint != "http://localhost:4000/v1" {
		t.Fatalf("default: %+v %v", proxy, err)
	}
	custom, err := New(LiteLLM, " https://example.test/gateway/v1/ ")
	if err != nil || custom.Endpoint != "https://example.test/gateway/v1" {
		t.Fatalf("custom: %+v %v", custom, err)
	}
	generic, err := New(OpenRouter, custom.Endpoint)
	if err != nil || generic.ID == custom.ID {
		t.Fatal("distinct Provider identities collapsed")
	}
}

func TestOpenRouterConnection(t *testing.T) {
	kind := OpenRouter
	for _, endpoint := range []string{"", "https://openrouter.ai", "https://openrouter.ai/api", "https://openrouter.ai/api/v1/"} {
		c, err := New(kind, endpoint)
		if err != nil || c.APIBase() != "https://openrouter.ai/api/v1" {
			t.Fatalf("endpoint %q: %+v %v", endpoint, c, err)
		}
	}
}

func TestUnknownProviderIsRejected(t *testing.T) {
	if _, err := New("unknown-provider", ""); err == nil {
		t.Fatal("unknown provider accepted")
	}
}

func TestCloudDefaultsAndCredentialScopes(t *testing.T) {
	for kind, endpoint := range map[ProviderKind]string{OpenAI: "https://api.openai.com/v1", Claude: "https://api.anthropic.com/v1", Gemini: "https://generativelanguage.googleapis.com/v1beta"} {
		c, err := New(kind, "")
		if err != nil || c.APIBase() != endpoint {
			t.Fatal(kind, c, err)
		}
		different, err := New(kind, "https://another.example/v1")
		if err != nil {
			t.Fatal(err)
		}
		if c.CredentialScope() == different.CredentialScope() || len(c.CredentialScope()) != 81 {
			t.Fatal("credential scope did not bind the full connection")
		}
	}
}
