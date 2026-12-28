// Purpose: Own bounded, revision-scoped SDK sessions for one workspace.
// Pattern: Reference-counted idle leases.
// Usage: Server, terminal and local tool operations borrow connections via Run.
// Related: internal/mcp/config.go, internal/mcp/client.go.
package mcp

import (
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sync/semaphore"

	"github.com/keonho-kim/meca/internal/config/credentials"
)

type Runtime struct {
	Apps           bool
	NonInteractive bool
	settings       settingsSnapshot
	NotifyInput    func()
	pending        map[string]question
	questionSeq    uint64
	dir, project   string
	vault          *credentials.Vault
	mu             sync.Mutex
	live           map[string]*connection
	closed         bool
	workers        sync.WaitGroup
}

type connection struct {
	oauth          bool
	active         map[*inputClock]struct{}
	exclusive      *inputClock
	discovery      discovery
	opening        chan struct{}
	http           *http.Transport
	events         []notification
	gate           *semaphore.Weighted
	session        *sdk.ClientSession
	users          int
	ready, retired bool
	timer          *time.Timer
}

func New(state, project string, vault *credentials.Vault) *Runtime {
	return &Runtime{dir: filepath.Join(state, "mcp"), project: project, vault: vault, live: make(map[string]*connection)}
}

func (r *Runtime) acquire(rev string) (*connection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, stale()
	}
	c := r.live[rev]
	if c == nil {
		if len(r.live) >= 8 {
			return nil, budget()
		}
		c = &connection{gate: semaphore.NewWeighted(MaxParallel), active: make(map[*inputClock]struct{})}
		r.live[rev] = c
		r.workers.Add(1)
	}
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	c.users++
	return c, nil
}

func (r *Runtime) release(rev string, c *connection) {
	r.mu.Lock()
	c.users--
	if c.users != 0 {
		r.mu.Unlock()
		return
	}
	if !c.ready && r.live[rev] == c {
		delete(r.live, rev)
		c.retired = true
	}
	if c.retired {
		r.mu.Unlock()
		r.closeSession(c)
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(2*time.Minute, func() {
		r.mu.Lock()
		if c.timer != timer || c.retired || c.users > 0 {
			r.mu.Unlock()
			return
		}
		delete(r.live, rev)
		c.retired = true
		r.mu.Unlock()
		r.closeSession(c)
	})
	c.timer = timer
	r.mu.Unlock()
}

func (r *Runtime) closeSession(c *connection) {
	defer r.workers.Done()
	if c.session != nil {
		c.session.Close()
	}
	if c.http != nil {
		c.http.CloseIdleConnections()
	}
}

func (r *Runtime) retire(rev string) {
	r.mu.Lock()
	c := r.live[rev]
	if c == nil {
		r.mu.Unlock()
		return
	}
	delete(r.live, rev)
	c.retired = true
	for clock := range c.active {
		clock.stop(context.Canceled)
	}
	if c.timer != nil {
		c.timer.Stop()
	}
	unused := c.users == 0
	r.mu.Unlock()
	if unused {
		r.closeSession(c)
	}
}

func (r *Runtime) Close() error {
	r.mu.Lock()
	r.closed = true
	revisions := make([]string, 0, len(r.live))
	for rev := range r.live {
		revisions = append(revisions, rev)
	}
	r.mu.Unlock()
	for _, rev := range revisions {
		r.retire(rev)
	}
	r.workers.Wait()
	r.settings.mu.Lock()
	r.settings.current = nil
	r.settings.mu.Unlock()
	return nil
}
