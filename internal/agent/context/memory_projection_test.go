// Purpose: Verify summary replacement, credential masking and release.
// Pattern: Context projection behavior tests.
// Usage: Context tests cover repeated post-compaction model calls.
// Related: internal/agent/context/request.go, internal/agent/context/projection.go.
package context

import (
	"strings"
	"testing"
)

func TestSummaryProjectionTracksUpdatesAndCredentials(t *testing.T) {
	var projection Projection
	version := 0
	in := Input{System: "rules", Memory: "summary secret", MaxBytes: 1 << 20, Projection: &projection, RedactionVersion: func() int { return version }}
	in.Redact = func(s string) string {
		if version > 0 {
			return strings.ReplaceAll(s, "secret", "masked")
		}
		return s
	}
	first, err := Build(in)
	if err != nil || !strings.Contains(first.Messages[1].Content, in.Memory) {
		t.Fatal("missing initial summary", err)
	}
	version++
	request, err := Build(in)
	if err != nil || strings.Contains(request.Messages[1].Content, "secret") {
		t.Fatal("stale protected summary", err)
	}
	in.Memory = "new summary"
	request, err = Build(in)
	if err != nil || !strings.HasSuffix(request.Messages[1].Content, in.Memory) {
		t.Fatal("summary replacement lost", err)
	}
	in.Memory = ""
	request, err = Build(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, message := range request.Messages {
		if strings.Contains(message.Content, "new summary") {
			t.Fatal("removed summary reached the model")
		}
	}
}
