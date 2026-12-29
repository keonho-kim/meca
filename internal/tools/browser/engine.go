// Purpose: Share bounded browser ownership across conversations without sharing their page state.
// Pattern: Process owner with short idle leases and a serialized read-only renderer.
// Usage: cmd/meca creates one engine and closes it after all request workers have joined.
// Related: internal/tools/browser/session.go, internal/tools/browser/chromium/render.go.
package browser

import (
	"context"
	"errors"
	"sync"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tools/browser/chromium"
	"github.com/keonho-kim/meca/internal/tools/browser/runtime"
	"github.com/keonho-kim/meca/internal/tools/browser/webfetch"
)

// Keep one render lane for bursts. Interactive pages have independent gates
// because their pinned refs, storage, cookies and navigation must not mix.
type Engine struct {
	stop     chan struct{}
	client   *webfetch.Client
	lane     chan struct{}
	renderer *chromium.Renderer
	paths    runtime.Paths
	release  func()
	expiry   *time.Timer
	mu       sync.Mutex
	active   map[*Session]time.Time
	timer    *time.Timer
	closed   bool
	workers  sync.WaitGroup
	cleanup  error
}

const (
	rendererIdle     = time.Second
	interactiveIdle  = time.Minute
	pressureInterval = 5 * time.Second
)

func NewEngine() *Engine {
	return &Engine{stop: make(chan struct{}), client: webfetch.NewClient(), lane: make(chan struct{}, 1), active: make(map[*Session]time.Time)}
}

func (e *Engine) stopRenderer() error {
	if e.expiry != nil {
		if e.expiry.Stop() {
			e.workers.Done()
		}
		e.expiry = nil
	}
	if e.renderer == nil {
		return nil
	}
	err := errors.Join(e.renderer.Close(), e.paths.Close())
	e.release()
	e.renderer, e.release, e.paths = nil, nil, runtime.Paths{}
	return err
}

func (e *Engine) evictIdleRenderer() error {
	if e == nil {
		return nil
	}
	select {
	case e.lane <- struct{}{}:
		defer func() { <-e.lane }()
		return e.stopRenderer()
	default:
		return nil
	}
}

func (e *Engine) render(ctx context.Context, holdsSlot bool, state, address string, main chromium.Response, load chromium.LoadResource, visible *string) (html string, err error) {
	// A slot owner must never wait behind a renderer requesting that slot.
	if holdsSlot {
		select {
		case e.lane <- struct{}{}:
		default:
			return "", fault.New(diag.ResourceExhausted, diag.BrowserCapacityFull)
		}
	} else {
		select {
		case e.lane <- struct{}{}:
		case <-e.stop:
			return "", context.Canceled
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	defer func() { <-e.lane }()
	e.mu.Lock()
	closed := e.closed
	e.mu.Unlock()
	if closed {
		return "", fault.Errorf(diag.BrowserClosed)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if e.renderer == nil {
		release, err := e.acquire(ctx, holdsSlot)
		if err != nil {
			return "", err
		}
		paths, err := runtime.OpenChrome(ctx, state)
		if err != nil {
			release()
			return "", err
		}
		renderer, err := chromium.Open(paths.Browser, state)
		if err != nil {
			release()
			return "", errors.Join(err, paths.Close())
		}
		e.renderer, e.paths, e.release = renderer, paths, release
	} else {
		if e.expiry != nil && e.expiry.Stop() {
			e.workers.Done()
		}
		e.expiry = nil
		if err := checkPressure(); err != nil {
			return "", errors.Join(err, e.stopRenderer())
		}
	}
	html, err = e.renderer.Render(ctx, address, main, load, visible)
	if err != nil {
		return "", errors.Join(err, e.stopRenderer())
	}
	if high, cause := processmemory.Pressure(); high || cause != nil {
		return html, e.stopRenderer()
	}
	e.workers.Add(1)
	var timer *time.Timer
	timer = time.AfterFunc(rendererIdle, func() {
		defer e.workers.Done()
		e.lane <- struct{}{}
		defer func() { <-e.lane }()
		if timer == e.expiry {
			e.expiry = nil
			e.recordCleanup(e.stopRenderer())
		}
	})
	e.expiry = timer
	return html, nil
}

func (e *Engine) recordCleanup(err error) {
	if err == nil {
		return
	}
	e.mu.Lock()
	if e.cleanup == nil {
		e.cleanup = err
	}
	e.mu.Unlock()
}

func (e *Engine) used(s *Session) bool {
	if e == nil {
		return true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return false
	}
	e.active[s] = time.Now()
	if e.timer == nil {
		e.schedule()
	}
	return true
}

func (e *Engine) forget(s *Session) {
	if e == nil {
		return
	}
	e.mu.Lock()
	delete(e.active, s)
	e.mu.Unlock()
}

func (e *Engine) schedule() {
	e.workers.Add(1)
	e.timer = time.AfterFunc(pressureInterval, e.sweep)
}

func (e *Engine) sweep() {
	defer e.workers.Done()
	high, _ := processmemory.Pressure()
	e.mu.Lock()
	var idle []*Session
	for s, when := range e.active {
		if high || time.Since(when) >= interactiveIdle {
			idle = append(idle, s)
		}
	}
	e.mu.Unlock()
	for _, s := range idle {
		select {
		case s.gate <- struct{}{}:
			e.mu.Lock()
			last, ok := e.active[s]
			e.mu.Unlock()
			if ok && (high || time.Since(last) >= interactiveIdle) {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				e.recordCleanup(s.closeLocked(ctx))
				cancel()
			}
			<-s.gate
		default:
		}
	}
	e.mu.Lock()
	e.timer = nil
	if !e.closed && len(e.active) > 0 {
		e.schedule()
	}
	e.mu.Unlock()
}

func (e *Engine) Close() error {
	e.mu.Lock()
	if !e.closed && e.stop != nil {
		close(e.stop)
	}
	e.closed = true
	if e.timer != nil && e.timer.Stop() {
		e.workers.Done()
	}
	var active []*Session
	for s := range e.active {
		active = append(active, s)
	}
	e.mu.Unlock()
	e.lane <- struct{}{}
	err := e.stopRenderer()
	<-e.lane
	e.workers.Wait()
	for _, s := range active {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err = errors.Join(err, s.Close(ctx))
		cancel()
	}
	return errors.Join(err, e.cleanup)
}
