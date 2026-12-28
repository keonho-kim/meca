// Purpose: Share in-flight tool discovery across peers without keeping results in a workspace cache.
// Pattern: One cancellable producer per connection, version and cursor.
// Usage: SDK pages are reused only within simultaneous Code Mode lookups or by the SDK itself.
// Related: internal/mcp/discovery.go, internal/mcp/admission.go.
package mcp

import (
	"context"
	"sync"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type discoveryKey struct{}
type pageKey struct {
	version *byte
	cursor  string
}
type toolPage struct {
	key    pageKey
	result *sdk.ListToolsResult
	done   chan struct{}
	err    error
}
type discoveryGroup struct {
	mu    sync.Mutex
	pages map[*connection]*toolPage
}
type discovery struct {
	mu      sync.Mutex
	version *byte
	flights map[pageKey]*toolPage
	reads   map[string]bool
}

func WithToolDiscovery(ctx context.Context) context.Context {
	return context.WithValue(ctx, discoveryKey{}, &discoveryGroup{pages: make(map[*connection]*toolPage)})
}

func (d *discovery) advance() {
	d.mu.Lock()
	d.version = new(byte)
	d.mu.Unlock()
}

func (c *connection) invalidateTools() {
	d := &c.discovery
	d.mu.Lock()
	d.version = new(byte)
	d.reads = nil
	d.mu.Unlock()
}

func (d *discovery) readOnly(name string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.reads[name]
}

func (c *connection) listTools(ctx context.Context, params *sdk.ListToolsParams) (*sdk.ListToolsResult, error) {
	if len(params.Meta) != 0 {
		return c.session.ListTools(ctx, params)
	}
	shared, _ := ctx.Value(discoveryKey{}).(*discoveryGroup)
	d := &c.discovery
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		d.mu.Lock()
		// An identity also distinguishes reconnects without pinning old sessions.
		if d.version == nil {
			d.version = new(byte)
		}
		key := pageKey{d.version, params.Cursor}
		p := d.flights[key]
		if shared != nil {
			shared.mu.Lock()
			if cached := shared.pages[c]; cached != nil && cached.key == key {
				p = cached
			}
			shared.mu.Unlock()
		}
		if p != nil {
			d.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-p.done:
				if p.err == context.Canceled || p.err == context.DeadlineExceeded {
					continue
				}
				return p.result, p.err
			}
		}
		if d.flights == nil {
			d.flights = make(map[pageKey]*toolPage)
		}
		p = &toolPage{key: key, done: make(chan struct{})}
		d.flights[key] = p
		d.mu.Unlock()
		p.result, p.err = c.session.ListTools(ctx, params)
		if p.err != nil && ctx.Err() != nil {
			p.err = ctx.Err()
		}
		d.mu.Lock()
		if p.err == nil && key.version == d.version {
			if shared != nil {
				shared.mu.Lock()
				shared.pages[c] = p
				shared.mu.Unlock()
			}
			d.observe(key, p.result)
		}
		delete(d.flights, key)
		close(p.done)
		d.mu.Unlock()
		return p.result, p.err
	}
}

// Only names, never tool schemas. Overflow falls back to exclusive execution.
func (d *discovery) observe(key pageKey, page *sdk.ListToolsResult) {
	if key.cursor == "" {
		d.reads = nil
	}
	for _, t := range page.Tools {
		if t == nil {
			continue
		}
		if t.Annotations == nil || !t.Annotations.ReadOnlyHint {
			delete(d.reads, t.Name)
			continue
		}
		if len(d.reads) < 512 && len(t.Name) <= 128 {
			if d.reads == nil {
				d.reads = make(map[string]bool)
			}
			d.reads[t.Name] = true
		}
	}
}
