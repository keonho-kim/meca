// Purpose: Offer a selected live browser viewport without building an always-on stream.
// Pattern: Opportunistic capture under the page owner gate.
// Usage: Local executors bind the observer once. Hidden previews do no browser work.
// Related: internal/runtime/surface/registry.go, internal/tools/browser/session.go.
package browser

import (
	"context"
	"encoding/json"
	"time"

	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func (s *Session) Observe(o surface.Observer) { s.observer = o }

func (s *Session) detach() {
	s.view.Detach()
	s.view = nil
	s.pointer = surface.Frame{}
}

func (s *Session) captureView(ctx context.Context, source *surface.Source) (surface.Frame, error) {
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	default:
		return surface.Frame{}, nil
	}
	if source != s.view || s.work == "" || s.stopped || !s.helperStarted {
		return surface.Frame{}, nil
	}
	page, err := s.screenshot(ctx, false)
	if err != nil {
		return surface.Frame{}, err
	}
	f := s.pointer
	f.PNG = page.Image
	f.Release = page.Close
	return f, nil
}

// Resolve before the interaction, since a click can replace the target.
// Only an active viewer pays for a location query.
func (s *Session) track(ctx context.Context, r Request) {
	s.pointer = surface.Frame{}
	if r.Target == "" || r.Action == "wait" || !s.view.Watched() {
		return
	}
	read, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
	defer cancel()
	data, err := s.invoke(read, "get", "box", r.Target)
	if err != nil {
		return
	}
	defer data.Close()
	var pos struct{ X, Y, Width, Height float64 }
	if json.Unmarshal(data.data, &pos) == nil && pos.Width > 0 && pos.Height > 0 {
		s.pointer = surface.Frame{X: pos.X + pos.Width/2, Y: pos.Y + pos.Height/2, Pointer: true}
	}
}
