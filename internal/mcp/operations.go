// Purpose: Route management and execution requests under the current workspace revision.
// Pattern: Cancellable operation boundary.
// Usage: TUI, server API and Code Mode call Run or Available.
// Related: internal/mcp/runtime.go, internal/mcp/client.go, internal/mcp/config.go.
package mcp

import (
	"context"
	"encoding/json"
	"errors"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/redaction"
)

// Choice exposes no endpoint, environment, credentials or launch arguments.
type Choice struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

func (e entry) handle() string {
	return "@" + e.Revision[:min(16, len(e.Revision))]
}

// Resolve accepts an unambiguous enabled name or a revision-specific @id.
func (r *Runtime) Resolve(id string) (Server, error) {
	if r == nil || id == "" {
		return Server{}, stale()
	}
	index, err := r.index()
	if err != nil {
		return Server{}, err
	}
	i, ok := index.byName[id]
	if !ok {
		return Server{}, stale()
	}
	if i < 0 {
		return Server{}, invalid("ambiguous server name; use the @id from list")
	}
	e := index.entries[i]
	return Server{Name: e.Name, Scope: e.Scope, Revision: e.Revision, Transport: e.Transport}, nil
}

func (r *Runtime) EnabledNames() string {
	if r == nil {
		return ""
	}
	index, err := r.index()
	if err != nil {
		return ""
	}
	return index.names
}

func (r *Runtime) enabled(e entry) bool {
	return !e.Disabled && (e.Project == "" || e.Project == r.project)
}

func (r *Runtime) Available() ([]Choice, error) {
	if r == nil {
		return []Choice{}, nil
	}
	index, err := r.index()
	if err != nil {
		return nil, err
	}
	entries := index.entries
	out := make([]Choice, 0, len(entries))
	for _, e := range entries {
		if r.enabled(e) {
			out = append(out, Choice{e.handle(), e.Name, e.Scope})
		}
	}
	return out, nil
}

func (r *Runtime) list(entries []entry) []Server {
	out := []Server{}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range entries {
		if e.Project != "" && e.Project != r.project {
			continue
		}
		e.Status = "idle"
		if e.Disabled {
			e.Status = "disabled"
		} else if c := r.live[e.Revision]; c != nil {
			e.Status = "connecting"
			if c.ready {
				e.Status = "connected"
			}
		}
		out = append(out, e.Server)
	}
	return out
}

func (r *Runtime) Run(ctx context.Context, q Request) (json.RawMessage, error) {
	if r == nil {
		return nil, stale()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	value, err := r.run(ctx, q)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(value)
	if err != nil || len(data) > 2<<20 {
		return nil, budget()
	}
	if q.Action != "list" && q.Action != "save" && q.Action != "remove" {
		data, err = redaction.RedactJSON(data, r.vault.Redact)
		if err != nil {
			return nil, invalid("result redaction")
		}
		if len(data) > 2<<20 {
			return nil, budget()
		}
	}
	return data, nil
}

func (r *Runtime) run(ctx context.Context, q Request) (any, error) {
	if q.Action == "pending" || q.Action == "respond" {
		return r.interact(q)
	}
	if q.Action == "registry" {
		return registry(ctx, q.Params)
	}
	if q.Action == "save" || q.Action == "remove" {
		return r.update(ctx, q)
	}
	if q.Action == "list" || q.Action == "disconnect" || q.Action == "catalog" {
		entries, err := r.load()
		if err != nil {
			return nil, err
		}
		if q.Action == "catalog" {
			return map[string]any{"servers": r.list(entries), "methods": InspectorMethods()}, nil
		}
		if q.Action == "disconnect" {
			i := r.match(entries, q.Server)
			if i < 0 || entries[i].Disabled || entries[i].Revision != q.Server.Revision {
				return nil, stale()
			}
			r.retire(q.Server.Revision)
		}
		return r.list(entries), nil
	}
	e, err := r.lookup(q.Server, false)
	if err != nil {
		return nil, err
	}
	if q.Action == "server-card" {
		return card(ctx, e)
	}
	if q.Action == "notifications" {
		r.mu.Lock()
		defer r.mu.Unlock()
		if c := r.live[e.Revision]; c != nil {
			return append([]notification{}, c.events...), nil
		}
		return []notification{}, nil
	}
	if q.Action == "reconnect" {
		r.retire(e.Revision)
	}
	c, err := r.acquire(e.Revision)
	if err != nil {
		return nil, err
	}
	defer r.release(e.Revision, c)
	select {
	case c.gate <- struct{}{}:
		defer func() { <-c.gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	r.mu.Lock()
	ctx, stop := context.WithCancelCause(ctx)
	clock := r.startClock(ctx, stop, c, q.Action == "tools/call")
	defer func() {
		r.mu.Lock()
		c.active = nil
		clock.timer.Stop()
		r.mu.Unlock()
		stop(context.Canceled)
	}()
	retired := c.retired
	r.mu.Unlock()
	if retired {
		return nil, stale()
	}
	e, err = r.lookup(q.Server, c.session == nil)
	if err != nil {
		return nil, err
	}
	if c.session == nil {
		c.session, err = r.connect(ctx, e, c)
		if err != nil {
			r.retire(e.Revision)
			return nil, failed(ctx, "connection")
		}
		r.mu.Lock()
		c.ready = true
		r.mu.Unlock()
	}
	if e.Sampling && q.Action == "tools/call" {
		r.mu.Lock()
		c.sampling = ctx
		r.mu.Unlock()
		defer func() { r.mu.Lock(); c.sampling = nil; r.mu.Unlock() }()
	}
	value, err := invoke(ctx, c, q, clock.token)
	if err != nil {
		var known *fault.Error
		if errors.As(err, &known) {
			return nil, err
		}
		return nil, failed(ctx, "operation")
	}
	return value, nil
}

func failed(ctx context.Context, op string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return fault.Errorf(diag.MCPError, op)
}
