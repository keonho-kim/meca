// Purpose: Adapt a scripted response to the model generator contract.
// Pattern: Function adapter for tests.
// Usage: Supply a generator to runtime, session, diagnostic and server fixtures.
// Related: internal/agent/model/model.go.
package modeltest

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/model"
)

type Generator func(context.Context, model.Request, func(model.Event) error) error

func (f Generator) Generate(ctx context.Context, request model.Request, emit func(model.Event) error) error {
	return f(ctx, request, emit)
}
