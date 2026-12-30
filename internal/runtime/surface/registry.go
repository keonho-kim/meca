// Purpose: Scope live agent views to a local conversation or the native gallery.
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
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Revision uint64 `json:"revision,omitempty"`
}
type Registry struct {
	// Changed is optional. The native shell observes activity transitions only.
	Changed    chan<- struct{}
	Active     atomic.Uint64
	generation uint64
	revision   uint64
	updated    chan struct{}
	mu         sync.Mutex
	sources    map[string]*Source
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
	reg.advanceLocked()
	if len(reg.sources) == 1 {
		reg.generation++
		reg.Active.Store(reg.generation)
		reg.notifyLocked()
	}
	return s
}
func (s *Source) Detach() {
	if s == nil {
		return
	}
	r := s.owner.Registry
	r.mu.Lock()
	if r.sources[s.ID] == s {
		delete(r.sources, s.ID)
		r.advanceLocked()
		if len(r.sources) == 0 {
			r.Active.Store(0)
			r.notifyLocked()
		}
	}
	r.mu.Unlock()
}

// Advance wakes the room only after an action releases its surface.
// Web-only conversations have no global gallery subscription.
func (s *Source) Advance() {
	if s == nil || s.owner.Registry.Changed == nil || !s.Watched() {
		return
	}
	r := s.owner.Registry
	r.mu.Lock()
	if r.sources[s.ID] == s {
		s.Revision++
		r.advanceLocked()
	}
	r.mu.Unlock()
}

// RefreshRoom wakes the existing gallery subscription for a presentation
// change without invalidating the individual screen frames.
func (r *Registry) RefreshRoom() {
	r.mu.Lock()
	r.advanceLocked()
	r.mu.Unlock()
}

func (r *Registry) advanceLocked() {
	r.revision++
	if r.updated != nil {
		close(r.updated)
		r.updated = nil
	}
}

func (s *Source) Watched() bool {
	return s != nil && s.observed.Load() > time.Now().UnixMilli()
}
func (r *Registry) notifyLocked() {
	select {
	case r.Changed <- struct{}{}:
	default:
	}
}

func (r *Registry) List(workspace, session string) []View {
	r.mu.Lock()
	out := []View{}
	for _, s := range r.sources {
		if s.owner.Workspace == workspace && s.session == session {
			out = append(out, s.View)
		}
	}
	r.mu.Unlock()
	return ordered(out)
}

// RoomViews waits for one native gallery change. Subscribe and check under
// the same lock so a new agent cannot slip between a snapshot and its watch.
func (r *Registry) RoomViews(ctx context.Context, after uint64) ([]View, uint64) {
	r.mu.Lock()
	if after != 0 && after == r.revision+1 {
		if r.updated == nil {
			r.updated = make(chan struct{})
		}
		change := r.updated
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, after
		case <-change:
		}
		r.mu.Lock()
	}
	revision := r.revision + 1
	out := make([]View, 0, len(r.sources))
	for _, s := range r.sources {
		out = append(out, s.View)
	}
	r.mu.Unlock()
	return ordered(out), revision
}

func ordered(out []View) []View {
	slices.SortFunc(out, func(a, b View) int {
		if diff := strings.Compare(a.Name, b.Name); diff != 0 {
			return diff
		}
		if diff := strings.Compare(a.Kind, b.Kind); diff != 0 {
			return diff
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}
func (r *Registry) Lookup(workspace, session, id string) Capture {
	return r.lookup(workspace, session, id, false)
}
func (r *Registry) RoomCapture(id string) Capture { return r.lookup("", "", id, true) }
func (r *Registry) lookup(workspace, session, id string, room bool) Capture {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.sources[id]
	if s == nil || !room && (s.owner.Workspace != workspace || s.session != session) {
		return nil
	}
	ttl := 3 * time.Second
	if room {
		ttl = 7 * time.Second
	}
	if until := time.Now().Add(ttl).UnixMilli(); until > s.observed.Load() {
		s.observed.Store(until)
	}
	return func(ctx context.Context) (Frame, error) { return s.capture(ctx, s) }
}
