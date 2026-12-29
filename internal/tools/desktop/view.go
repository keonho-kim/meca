// Purpose: Supply a live window image only to a local observer of this task.
// Pattern: Non-queuing capture under the session lease, with explicit payload release.
// Usage: Window bounds map the last verified element to the captured content.
// Related: internal/runtime/surface/registry.go, internal/tools/desktop/windows.go.
package desktop

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func (s *Session) captureView(ctx context.Context, source *surface.Source) (out surface.Frame, err error) {
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	default:
		return out, nil
	}
	if source != s.view || s.env == nil || s.window.ID == "" {
		return out, nil
	}
	w, err := s.selectWindow(ctx, s.window.ID)
	if err != nil {
		return out, err
	}
	lease := processmemory.NewPayloadLease()
	defer func() {
		if err != nil {
			lease.Close()
		}
	}()
	if err = lease.Resize(surface.FrameLimit); err != nil {
		return out, err
	}
	path := filepath.Join(s.env.dir, "window.png")
	defer os.Remove(path)
	if err = s.call(ctx, nil, "screenshot", path, "--window-id", w.ID); err != nil {
		return out, err
	}
	if out.PNG, err = surface.ReadPNG(path); err != nil {
		return out, err
	}
	if err = lease.Resize(len(out.PNG)); err != nil {
		return out, err
	}
	out.Release = lease.Close
	b, p := w.Bounds, s.point
	if b.Width > 0 && b.Height > 0 && p.Width > 0 && p.Height > 0 {
		if cfg, cause := png.DecodeConfig(bytes.NewReader(out.PNG)); cause == nil {
			out.X = (p.X + p.Width/2 - b.X) * float64(cfg.Width) / b.Width
			out.Y = (p.Y + p.Height/2 - b.Y) * float64(cfg.Height) / b.Height
			out.Pointer = true
		}
	}
	return out, nil
}
