// Purpose: Cancel only stalled network waits and pause the watchdog while consumers process data.
// Pattern: Request lifecycle owner.
// Usage: SendOnce transfers the idle watchdog to the returned response body.
// Related: internal/provider/transport/transport.go, internal/provider/httpclient/idle_test.go.
package transport

import (
	"context"
	"io"
	"time"

	"github.com/keonho-kim/meca/internal/runtime/watchdog"
)

const DefaultIdleTimeout = 3 * time.Minute

type idleBody struct {
	io.ReadCloser
	watch *watchdog.Watch
}

func (b *idleBody) Read(p []byte) (int, error) {
	b.watch.Restart()
	n, err := b.ReadCloser.Read(p)
	b.watch.Pause()
	if cause := context.Cause(b.watch.Context()); cause != nil {
		return n, cause
	}
	return n, err
}
func (b *idleBody) Close() error {
	b.watch.Close()
	return b.ReadCloser.Close()
}
