// Purpose: Connect the execution-owned representation policy to projection and bounded diagnostics.
// Pattern: Runtime composition boundary.
// Usage: request supplies this callback to the redacted immutable history projection.
// Related: internal/agent/context/representation/selector.go, internal/agent/run/run.go.
package run

import (
	"context"
	"time"

	"github.com/keonho-kim/meca/internal/agent/context/representation"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

func (s *execution) representToolResult(ctx context.Context) func(string) string {
	if s.context.toolRepresentation == nil {
		var counter representation.TokenComparer
		if g, ok := s.runner.Generator.(interface {
			representation.TokenComparer
			TokenComparisonEnabled() bool
		}); ok && g.TokenComparisonEnabled() {
			counter = g
		}
		s.context.toolRepresentation = representation.NewSelector(s.runner.Model, counter)
	}
	return func(source string) string {
		started := time.Now()
		selected := s.context.toolRepresentation.Select(ctx, source)
		if selected.Measured {
			if selected.Content == source {
				diagnostics.Log(ctx, diag.ContextRepresented, "operation", "lossless_context", "status", "original", "duration_ms", time.Since(started).Milliseconds())
			} else {
				diagnostics.Log(ctx, diag.ContextRepresented, "operation", "lossless_context", "status", "adopted", "input_tokens", selected.After, "input_source", "tokenizer", "count", selected.Before-selected.After, "bytes", len(selected.Content), "duration_ms", time.Since(started).Milliseconds())
			}
		}
		if selected.Content != source {
			return s.runner.Redact(selected.Content)
		}
		return source
	}
}
