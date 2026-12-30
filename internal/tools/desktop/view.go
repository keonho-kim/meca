// Purpose: Supply a live window image only to a local observer of this task.
// Pattern: Non-queuing capture under the session lease, with explicit payload release.
// Usage: Window bounds map the last verified element to the captured content.
// Related: internal/runtime/surface/registry.go, internal/tools/desktop/windows.go.
package desktop

import (
	"context"
	"image"
	"os"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func (s *Session) captureView(ctx context.Context, source *surface.Source) (out surface.Frame, err error) {
	if source != s.view || s.env == nil || s.window.ID == "" {
		return out, nil
	}
	w, err := s.selectWindow(ctx, s.window.ID)
	if err != nil {
		return out, err
	}
	var cfg image.Config
	lease := processmemory.NewPayloadLease()
	if s.env.guest != nil {
		// The clone's share is read-only. Omitting a path makes Agent Desktop
		// return the selected guest window inline through its existing channel.
		var reply struct{ Data []byte }
		if err = s.call(ctx, &reply, "screenshot", "--window-id", w.ID); err == nil {
			if err = lease.Resize(len(reply.Data)); err == nil {
				out.PNG, cfg, err = surface.CheckPNG(reply.Data)
			}
		}
	} else {
		path := filepath.Join(s.env.dir, "window.png")
		defer os.Remove(path)
		if err = s.call(ctx, nil, "screenshot", path, "--window-id", w.ID); err == nil {
			out.PNG, cfg, err = surface.ReadPNG(path, lease)
		}
	}
	if err != nil {
		lease.Close()
		return out, err
	}
	out.Release = lease.Close
	b, p := w.Bounds, s.point
	if b.Width > 0 && b.Height > 0 && p.Width > 0 && p.Height > 0 {
		out.X = (p.X + p.Width/2 - b.X) * float64(cfg.Width) / b.Width
		out.Y = (p.Y + p.Height/2 - b.Y) * float64(cfg.Height) / b.Height
		out.Pointer = out.X >= 0 && out.Y >= 0 && out.X < float64(cfg.Width) && out.Y < float64(cfg.Height)
	}
	return out, nil
}
