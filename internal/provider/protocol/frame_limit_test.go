// Purpose: Reject oversized records at the NDJSON and SSE framing boundaries.
// Pattern: Controllable stream input boundary tests.
// Usage: go test ./internal/provider/protocol -run TestStreamFrameLimits.
// Related: internal/provider/protocol/stream.go, internal/provider/protocol/lines.go.
package protocol

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestStreamFrameLimits(t *testing.T) {
	const limit = 8192
	// The reader limits the frame before provider-specific decoding.
	longLine := strings.Repeat("x", limit+1)
	for _, tc := range []struct {
		name       string
		provider   connection.ProviderKind
		mime, wire string
	}{
		{"ndjson", connection.Ollama, "application/x-ndjson", longLine},
		{"sse line", connection.OpenAI, "text/event-stream", longLine},
		{"sse multiline", connection.OpenAI, "text/event-stream", strings.Repeat("data: "+strings.Repeat("x", 2048)+"\n", 5)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := &http.Response{Header: http.Header{"Content-Type": {tc.mime}}, Body: io.NopCloser(strings.NewReader(tc.wire))}
			var truncated *modelapi.OutputLimitError
			err := readResponse(t.Context(), response, tc.provider, limit, func(modelapi.Event) error { return nil })
			if !errors.As(err, &truncated) {
				t.Fatal("frame budget not enforced before decoding", err)
			}
		})
	}
}
