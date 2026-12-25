// Purpose: Publish contention at execution boundaries without retaining work payloads.
// Pattern: Optional request-scoped callback.
// Usage: The Swarm coordinator binds one callback per child.
// Related: internal/tools/workspacegate/gate.go, internal/processmemory/codemode.go.
package admission

import "context"

type key struct{}
type controlKey struct{}

func Observe(ctx context.Context, notify func(string)) context.Context {
	return context.WithValue(ctx, key{}, notify)
}

func Waiting(ctx context.Context, reason string) {
	if f, ok := ctx.Value(key{}).(func(string)); ok {
		f(reason)
	}
}

// Ordinary child scripts leave one admission available for the owner of
// an active process. The owner can still stop it under workspace contention.
func OrdinaryChild(ctx context.Context) context.Context {
	return context.WithValue(ctx, controlKey{}, true)
}
func ReserveControl(ctx context.Context) bool { return ctx.Value(controlKey{}) != nil }
