// Purpose: Distinguish provider progress from traffic and pause for local processing.
// Pattern: Response-owned generation window.
// Usage: Generation touches on output. Consumer work and cooldowns suspend the remaining window.
// Related: internal/provider/transport/idle.go, internal/provider/transport/throttle.go.
package transport

import (
	"context"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/watchdog"
)

type watchKey struct{}

type ContentWatch struct{ *watchdog.Watch }

func WatchContent(parent context.Context, interval time.Duration) *ContentWatch {
	return &ContentWatch{watchdog.New(parent, interval, func() error { return fault.New(diag.DeadlineExceeded, diag.ProviderNoContentProgress, interval) })}
}

func (w *ContentWatch) Context() context.Context {
	return context.WithValue(w.Watch.Context(), watchKey{}, w)
}

func (w *ContentWatch) Consume(fn func() error) error {
	w.Pause()
	defer w.Resume()
	return fn()
}
