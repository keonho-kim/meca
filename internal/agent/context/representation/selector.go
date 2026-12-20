// Purpose: Own optional representation admission, measured adoption and failure state for one execution.
// Pattern: Execution-scoped model-context policy.
// Usage: Agent runs and contexteval own a Selector; the provider supplies only token counting.
// Related: internal/agent/context/representation/encode.go, internal/agent/run/context_representation.go.
package representation

import (
	"context"
	"time"

	"github.com/keonho-kim/meca/internal/processmemory"
)

// TokenComparer counts text with the selected loaded model without generation.
type TokenComparer interface {
	CompareTextTokens(context.Context, string, string, string) (int, int, error)
}

type Selection struct {
	Content       string
	Before, After int
	Measured      bool
	Err           error
}

// Selector is owned by one serial execution, including its immutable projection.
// It retains no source bodies or candidates.
type Selector struct {
	model    string
	counter  TokenComparer
	disabled bool
}

func NewSelector(model string, counter TokenComparer) *Selector {
	return &Selector{model: model, counter: counter}
}

func (s *Selector) Select(ctx context.Context, source string) Selection {
	result := Selection{Content: source}
	if s == nil || s.disabled || ctx.Err() != nil {
		return result
	}
	bytes := WorkspaceBytes(source)
	if bytes == 0 {
		return result
	}
	workspace := processmemory.NewContextLease()
	defer workspace.Close()
	if workspace.Resize(bytes) != nil {
		return result
	}
	candidate := Encode(source)
	if candidate == source || ctx.Err() != nil {
		return result
	}
	if s.counter == nil {
		// Local byte savings are not a token count. Never probe a provider to estimate them.
		if len(source)-len(candidate) >= 32 {
			result.Content = candidate
		}
		return result
	}
	measured, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	result.Measured = true
	result.Before, result.After, result.Err = s.counter.CompareTextTokens(measured, s.model, source, candidate)
	if result.Err != nil {
		s.disabled = true
		return result
	}
	if result.After >= 1 && result.Before-result.After >= 32 {
		result.Content = candidate
	}
	return result
}
