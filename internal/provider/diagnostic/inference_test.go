// Purpose: Verify connection and Thinking diagnostics retain the diagnostic role's parameters.
// Pattern: Generator contract test.
// Usage: go test ./internal/provider/diagnostic -run TestInferenceDiagnostics.
// Related: internal/provider/diagnostic/check.go.
package diagnostic

import (
	"context"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type generatorFunc func(context.Context, modelapi.Request, func(modelapi.Event) error) error

func (f generatorFunc) Generate(ctx context.Context, r modelapi.Request, emit func(modelapi.Event) error) error {
	return f(ctx, r, emit)
}
func TestInferenceDiagnostics(t *testing.T) {
	roles := inference.Defaults()
	roles.Diagnostic.Temperature = 0.05
	roles.Diagnostic.MaxOutputTokens = 1024
	calls := 0
	generate := generatorFunc(func(_ context.Context, r modelapi.Request, emit func(modelapi.Event) error) error {
		calls++
		if r.Temperature == nil || *r.Temperature != 0.05 || r.MaxOutput != 1024 {
			t.Fatalf("diagnostic settings lost: %+v", r)
		}
		text := "391"
		thinking := ""
		if r.Thinking != nil && *r.Thinking {
			thinking = "Checking the product."
		}
		return emit(modelapi.Event{Delta: text, Thinking: thinking, Done: true})
	})
	caps, err := Check(context.Background(), generate, connection.Selection{Model: "alias", ThinkingSupported: true, Details: &connection.ModelInfo{Reasoning: &connection.Reasoning{On: true}}}, &roles)
	if err != nil || !caps.Thinking || !caps.Chat {
		t.Fatalf("caps=%+v %v", caps, err)
	}
	if err := Effort(context.Background(), generate, "alias", "high", &roles); err != nil {
		t.Fatal(err)
	}
	if calls != 4 {
		t.Fatalf("calls=%d", calls)
	}
}
