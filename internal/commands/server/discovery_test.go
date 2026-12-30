// Purpose: Verify named direct-provider discovery retains its selection without an external host reference.
// Pattern: Server use-case regression test with a controlled discovery boundary.
// Usage: go test ./internal/commands/server -run TestDiscoverAndDiagnoseDirectModel.
// Related: internal/commands/server/discovery.go, internal/commands/server/fixture_test.go.
package server

import (
	"context"
	"testing"

	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/setup"
)

func TestDiscoverAndDiagnoseDirectModel(t *testing.T) {
	s := detailFixture(&detailHistory{}, &credentials.Vault{})
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	var called bool
	check := func(selected connection.Selection, credential string) {
		t.Helper()
		if selected.External != nil || selected.Connection.Kind != connection.Ollama || selected.Model != "served-model" || credential != "fixture-key" {
			t.Fatal("direct-provider lookup changed its selection")
		}
	}
	s.options.Discover = func(_ context.Context, selected connection.Selection, credential string, _ setup.Defaults) ([]connection.ModelInfo, *connection.Selection, error) {
		called = true
		check(selected, credential)
		return []connection.ModelInfo{{ID: "served-model"}}, nil, nil
	}
	settings := ModelSettings{Provider: "ollama", Name: "served-model", Credential: "fixture-key"}
	values, err := s.Discover(t.Context(), settings)
	if err != nil || !called || len(values) != 1 || values[0].ID != "served-model" {
		t.Fatal("named direct-provider discovery failed", values, called, err)
	}
	called = false
	s.options.Diagnose = func(_ context.Context, selected connection.Selection, credential string) (connection.Capabilities, error) {
		called = true
		check(selected, credential)
		return connection.Capabilities{}, nil
	}
	if _, err := s.Diagnose(t.Context(), settings); err != nil || !called {
		t.Fatal("diagnostics did not use the selected provider", err)
	}
	called = false
	settings.Name = ""
	if _, err := s.Diagnose(t.Context(), settings); err == nil || called {
		t.Fatal("sent an incomplete lookup")
	}
}
