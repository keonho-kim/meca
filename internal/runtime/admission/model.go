// Purpose: Lend a generation permit back while a provider blocks admission.
// Pattern: Optional callbacks on the serialized model stream, not a second queue.
// Usage: Retry re-enters through its normal event. A cooldown resumes in place.
// Related: internal/agent/run/usage.go, internal/provider/transport/throttle.go.
package admission

import "context"

type modelKey struct{}
type permit struct {
	release func()
	acquire func(context.Context) error
}

func WithModel(ctx context.Context, release func(), acquire func(context.Context) error) context.Context {
	return context.WithValue(ctx, modelKey{}, permit{release, acquire})
}

// YieldModel returns the original admission path, if the request owns a slot.
// The stream owns the permit until it returns or synchronously emits an event.
func YieldModel(ctx context.Context) func(context.Context) error {
	p, ok := ctx.Value(modelKey{}).(permit)
	if !ok {
		return nil
	}
	p.release()
	return p.acquire
}
