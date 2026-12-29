// Purpose: Publish live per-agent views only to a matching local conversation.
// Pattern: Pull-based observation. Producers own their gates and image lifetimes.
// Usage: Browser and desktop bind a Source on first use and detach on close.
// Related: internal/serverapi/ui_views.go, internal/commands/teamrequest/request.go.
package surface

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type ownerKey struct{}
type nameKey struct{}

func WithConversation(ctx context.Context, session string) context.Context {
	return context.WithValue(ctx, ownerKey{}, session)
}
func WithName(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, nameKey{}, name)
}
func Name(ctx context.Context) string {
	if n, _ := ctx.Value(nameKey{}).(string); n != "" {
		return n
	}
	return "MECA"
}

// A capture can return an empty frame when the agent is busy. Frames and
// cursor positions never enter the journal or the model's input.
type Frame struct {
	PNG     []byte
	X, Y    float64
	Pointer bool
	Release func()
}
type Capture func(context.Context) (Frame, error)
type Producer func(context.Context, *Source) (Frame, error)
type View struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}
type Registry struct {
	mu      sync.Mutex
	sources map[string]*Source
}
type Observer struct {
	Registry  *Registry
	Workspace string
}
type Source struct {
	View
	owner    Observer
	session  string
	capture  Producer
	observed atomic.Int64
}

func (o Observer) Attach(ctx context.Context, kind string, capture Producer) *Source {
	reg := o.Registry
	session, _ := ctx.Value(ownerKey{}).(string)
	if reg == nil || session == "" || o.Workspace == "" {
		return nil
	}
	s := &Source{View: View{ID: rand.Text(), Name: Name(ctx), Kind: kind}, owner: o, session: session, capture: capture}
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if reg.sources == nil {
		reg.sources = make(map[string]*Source)
	}
	reg.sources[s.ID] = s
	return s
}
func (s *Source) Detach() {
	if s == nil {
		return
	}
	r := s.owner.Registry
	r.mu.Lock()
	delete(r.sources, s.ID)
	r.mu.Unlock()
}
func (s *Source) Watched() bool {
	return s != nil && s.observed.Load() > time.Now().UnixMilli()
}
func (r *Registry) List(workspace, session string) []View {
	out := []View{}
	r.mu.Lock()
	for _, s := range r.sources {
		if s.owner.Workspace == workspace && s.session == session {
			out = append(out, s.View)
		}
	}
	r.mu.Unlock()
	slices.SortFunc(out, func(a, b View) int {
		if diff := strings.Compare(a.Name, b.Name); diff != 0 {
			return diff
		}
		return strings.Compare(a.Kind, b.Kind)
	})
	return out
}
func (r *Registry) Lookup(workspace, session, id string) Capture {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.sources[id]
	if s == nil || s.owner.Workspace != workspace || s.session != session {
		return nil
	}
	s.observed.Store(time.Now().Add(3 * time.Second).UnixMilli())
	return func(ctx context.Context) (Frame, error) { return s.capture(ctx, s) }
}
