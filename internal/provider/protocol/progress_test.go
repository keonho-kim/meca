// Purpose: Distinguish real opaque reasoning progress from empty or repeated continuation fragments.
// Pattern: Provider stream event contract tests.
// Usage: go test ./internal/provider/protocol -run TestReasoningProgress.
// Related: internal/provider/protocol/chunk.go, internal/provider/protocol/chat/reasoning.go.
package protocol

import (
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestReasoningProgress(t *testing.T) {
	for _, tc := range []struct {
		provider      connection.ProviderKind
		empty, opaque []byte
	}{
		{connection.OpenRouter, []byte(`{"choices":[{"delta":{"reasoning_details":[{"type":"reasoning.text","text":""}]}}]}`), []byte(`{"choices":[{"delta":{"reasoning_details":[{"type":"reasoning.encrypted","data":"opaque-reasoning"}]}}]}`)},
		{connection.OpenAI, nil, []byte(`{"type":"response.output_item.done","output_index":0,"item":{"id":"rs_one","type":"reasoning","summary":[],"encrypted_content":"opaque"}}`)},
	} {
		t.Run(string(tc.provider), func(t *testing.T) {
			s := streamState{provider: tc.provider}
			progress := 0
			check := func(body []byte, want int) {
				t.Helper()
				err := s.consume(body, false, func(event modelapi.Event) error {
					if event.Progress {
						progress++
					}
					return nil
				})
				if err != nil || progress != want {
					t.Fatalf("progress=%d want=%d err=%v", progress, want, err)
				}
			}
			if tc.empty != nil {
				check(tc.empty, 0)
			}
			check(tc.opaque, 1)
			check(tc.opaque, 1)
		})
	}
}
