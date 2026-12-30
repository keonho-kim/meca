// Purpose: Scope provider environment credentials to the official connection.
// Pattern: Shared authentication policy.
// Usage: Setup resolves the key, selectors expose its name and shells omit every alias.
// Related: internal/provider/connection/catalog.go, internal/provider/setup/setup.go, internal/tools/local/command.go.
package connection

import (
	"os"
	"strings"
)

var providerKeys = [...]struct {
	kind ProviderKind
	name string
}{
	{OpenAI, "OPENAI_API_KEY"},
	{OpenRouter, "OPENROUTER_API_KEY"},
	{Gemini, "GEMINI_API_KEY"},
	{Gemini, "GOOGLE_API_KEY"},
	{Claude, "ANTHROPIC_API_KEY"},
	{Claude, "CLAUDE_API_KEY"},
}

// EnvironmentKey returns only the variable name and never overrides a saved credential.
func (c Connection) EnvironmentKey() string {
	if c.CredentialRef != "" {
		return ""
	}
	for _, p := range Providers() {
		if c.Kind == p.Kind && c.Endpoint == p.Endpoint {
			return p.EnvironmentKey()
		}
	}
	return ""
}

// EnvironmentKey describes the default endpoint without exposing credentials to clients.
func (p Provider) EnvironmentKey() string {
	for _, key := range providerKeys {
		if key.kind == p.Kind && strings.TrimSpace(os.Getenv(key.name)) != "" {
			return key.name
		}
	}
	return ""
}

func IsProviderKey(name string) bool {
	for _, key := range providerKeys {
		if name == key.name {
			return true
		}
	}
	return false
}

// EnvironmentSecrets yields every configured provider alias for private masking.
func EnvironmentSecrets(yield func(string) bool) {
	for _, key := range providerKeys {
		if v := strings.TrimSpace(os.Getenv(key.name)); v != "" && !yield(v) {
			return
		}
	}
}
