// Purpose: Verify sampling transport, explicit provider-default policy and request replay on retries.
// Pattern: HTTP contract tests with buffered responses and virtual retry time.
// Usage: go test ./internal/provider/httpclient -run TestTemperature.
// Related: internal/provider/protocol/request.go, internal/provider/transport/retry.go.
package httpclient

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestTemperatureProviderRequestsAndRetries(t *testing.T) {
	for _, provider := range connection.Providers() {
		// Zero must survive omitempty. A fractional value catches rounding.
		// Providers which forbid overrides only need the omission case.
		omit := provider.Kind == connection.OpenAI || provider.Kind == connection.Claude
		values := []float64{0.7}
		if !omit {
			values = append(values, 0)
		}
		for _, value := range values {
			t.Run(fmt.Sprintf("%s/%g", provider.Kind, value), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					var calls int
					client := bufferedClient(t, provider.Kind, func(w http.ResponseWriter, r *http.Request) {
						var body struct {
							Temperature *float64 `json:"temperature"`
							Generation  struct {
								Temperature *float64 `json:"temperature"`
							} `json:"generationConfig"`
							Options struct {
								Temperature *float64 `json:"temperature"`
							} `json:"options"`
						}
						if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
							t.Error(err)
						}
						got := body.Temperature
						if provider.Kind == connection.Ollama {
							got = body.Options.Temperature
							if body.Temperature != nil {
								t.Error("native temperature leaked to top level")
							}
						}
						if provider.Kind == connection.Gemini {
							got = body.Generation.Temperature
						}
						if omit {
							if got != nil {
								t.Error("unsupported sampling override sent to first-party API")
							}
						} else if got == nil || *got != value {
							t.Errorf("temperature lost: %+v", body)
						}
						calls++
						if calls == 1 {
							http.Error(w, "temporary", http.StatusServiceUnavailable)
							return
						}
						w.Header().Set("Content-Type", "application/json")
						writeProviderSuccess(w, provider.Kind, "ok")
					})
					request := recoveryRequest()
					request.Temperature = &value
					if err := client.Generate(t.Context(), request, func(modelapi.Event) error { return nil }); err != nil {
						t.Fatal(err)
					}
					if calls != 2 {
						t.Fatalf("attempts=%d", calls)
					}
				})
			})
		}
	}
}
