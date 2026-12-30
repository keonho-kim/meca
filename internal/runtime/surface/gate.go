// Purpose: Serialize one surface's actions, previews, idle eviction and shutdown.
// Pattern: A cancellable gate per browser or desktop session.
// Usage: Actions wait, passive previews and idle eviction skip occupied sessions.
// Related: internal/tools/browser/session.go, internal/tools/desktop/session.go.
package surface

import (
	"context"
	"sync"
	"time"
)

type Gate struct {
	token   chan struct{}
	mu      sync.Mutex
	waiters int
	preview context.CancelFunc
}

func NewGate() Gate { return Gate{token: make(chan struct{}, 1)} }

func (g *Gate) Enter(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if g.TryEnter() {
		return nil
	}
	g.mu.Lock()
	if g.preview != nil {
		g.preview()
	}
	g.waiters++
	g.mu.Unlock()
	defer func() { g.mu.Lock(); g.waiters--; g.mu.Unlock() }()
	select {
	case g.token <- struct{}{}:
		if err := ctx.Err(); err != nil {
			g.Leave()
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (g *Gate) TryEnter() bool {
	select {
	case g.token <- struct{}{}:
		return true
	default:
		return false
	}
}
func (g *Gate) Leave() { <-g.token }

// Preview never queues. A real action cancels an in-flight capture and joins
// its cleanup through the same token before using the session.
func (g *Gate) Preview(produce Producer) Producer {
	return func(ctx context.Context, source *Source) (Frame, error) {
		g.mu.Lock()
		if g.waiters > 0 || ctx.Err() != nil || !g.TryEnter() {
			g.mu.Unlock()
			return Frame{}, nil
		}
		capture, cancel := context.WithCancel(ctx)
		g.preview = cancel
		g.mu.Unlock()
		defer func() {
			g.mu.Lock()
			g.preview = nil
			g.Leave()
			g.mu.Unlock()
			cancel()
		}()
		frame, err := produce(capture, source)
		if capture.Err() != nil {
			if frame.Release != nil {
				frame.Release()
			}
			return Frame{}, ctx.Err()
		}
		return frame, err
	}
}

// Shutdown gives cleanup an independent window if the parent has already stopped.
func (g *Gate) Shutdown(ctx context.Context, stop func(context.Context) error) error {
	if ctx.Err() != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		ctx = cleanup
	}
	if err := g.Enter(ctx); err != nil {
		return err
	}
	defer g.Leave()
	return stop(ctx)
}
