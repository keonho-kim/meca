// Purpose: Verify opaque aliases and Thinking preferences survive image-only capability checks.
// Pattern: Provider setup integration tests.
// Usage: go test ./internal/provider/setup.
// Related: internal/provider/setup/setup.go, internal/provider/connection/reasoning_options.go.
package setup

import (
	"net/http"
	"net/http/httptest"
	"testing"

	modelconn "github.com/keonho-kim/meca/internal/provider/connection"
)

func TestAliasReasoningPreferences(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rejectImageProbe(t, w, r) {
			return
		}
		if r.Method != http.MethodGet {
			t.Errorf("setup unexpectedly generated a response: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	connection, err := modelconn.New(modelconn.VLLM, server.URL)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, model                       string
		defaultThinking, previousThinking *bool
		effort                            *string
	}{
		{"inherited", "models/bin/model114", nil, nil, nil},
		{"enabled", "team-coder", new(true), nil, nil},
		{"disabled", "team-coder", nil, new(false), nil},
		{"effort", "team-coder", nil, new(false), new("low")},
		{"cleared", "team-coder", nil, new(false), new("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous := modelconn.Selection{}
			want := tc.defaultThinking
			if tc.previousThinking != nil {
				previous = modelconn.Selection{Connection: connection, Model: tc.model, Thinking: tc.previousThinking, ReasoningEffort: tc.effort, Details: &modelconn.ModelInfo{ID: tc.model}}
				want = tc.previousThinking
			}
			prepared, err := Prepare(t.Context(), connection, "", tc.model, Defaults{Thinking: tc.defaultThinking}, previous, nil)
			if err != nil {
				t.Fatal(err)
			}
			if prepared.Client == nil || prepared.Selection == nil {
				t.Fatal("connection ownership not transferred")
			}
			defer prepared.Client.Close()
			selected := prepared.Selection
			if selected.Model != tc.model || !selected.ThinkingSupported || (selected.Thinking == nil) != (want == nil) || want != nil && *selected.Thinking != *want || selected.Effort() != previous.Effort() {
				t.Fatalf("unexpected selection %+v", selected)
			}
		})
	}
}
