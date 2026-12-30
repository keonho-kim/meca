// Purpose: Diagnose cache reuse without logging private requests or their digests.
// Pattern: Opt-in diagnostics over consecutive model requests.
// Usage: Run go test ./internal/agent/model -run WireTrace.
// Related: internal/agent/model/wire_trace.go, internal/diagnostics/attrs.go.
package model

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/diagnostics"
)

func TestWireTraceKeepsOnlyMeasurements(t *testing.T) {
	var output bytes.Buffer
	sink, err := diagnostics.New(diagnostics.Options{Writer: &output, Level: slog.LevelDebug, Redact: func(s string) string { return s }})
	if err != nil {
		t.Fatal(err)
	}
	ctx := TraceRequests(diagnostics.WithSink(t.Context(), sink))
	const private = "confidential-fixture"
	req := Request{Tools: []tool.Definition{{Name: "codemode"}}, Messages: []Message{{Role: "user", Content: private}}}
	prefix := strings.Repeat("x", 1024)
	for _, suffix := range []string{"request", "answer", ""} {
		if suffix == "answer" {
			req.Messages = append(req.Messages, Message{Role: "tool", Content: private, TransientObservation: true})
		}
		if suffix == "" {
			req.Messages = req.Messages[:1]
		}
		body := prefix + suffix + private
		ObserveWire(ctx, req, strings.NewReader(body), len(body))
		ObserveCache(ctx, &TokenUsage{Input: 500, CacheRead: 200, Breakdown: Breakdown{MeasuredInput: 500}})
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	log := output.String()
	if strings.Contains(log, private) || strings.Contains(log, prefix) {
		t.Fatal("request contents reached diagnostics")
	}
	for _, label := range []string{"wire_prefix", "cache_comparison", `"prefix_bytes":1024`, `"cache_read":200`, "observation", "removed"} {
		if !strings.Contains(log, label) {
			t.Errorf("missing %s", label)
		}
	}
}
