//go:build desktop

// Purpose: Keep one secondary live gallery independent of primary workspace windows.
// Pattern: Named Wails window owned by the native event loop.
// Usage: Room events enqueue native operations without blocking agent actions.
// Related: internal/desktop/shell/windows.go, internal/desktop/monitor/room.go.
package shell

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/keonho-kim/meca/internal/desktop/monitor"
)

const roomName = "monitoring-room"

func (s *Shell) presentRoom(action monitor.Action) {
	application.InvokeAsync(func() {
		if s.quitting.Load() {
			return
		}
		w, open := s.app.Window.GetByName(roomName)
		if action == monitor.Close {
			if open {
				w.Close()
			}
			return
		}
		if open {
			if action == monitor.Focus {
				if w.IsMinimised() {
					w.Restore()
				}
				w.Show().Focus()
			}
			return
		}
		// Keep the single-use native login ticket in the fragment.
		base, fragment, _ := strings.Cut(s.link(true), "#")
		s.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name: roomName, Title: "MECA · " + s.text("Monitoring Room"), URL: base + "?monitor=1#" + fragment,
			Width: 1120, Height: 730, MinWidth: 360, MinHeight: 320,
			ShowInactive: action == monitor.Show,
		})
	})
}

// A monitor cannot become a workspace, own its placement or keep it open.
func (s *Shell) workspaceWindows() []application.Window {
	windows := s.app.Window.GetAll()
	out := windows[:0]
	for _, w := range windows {
		if w.Name() != roomName {
			out = append(out, w)
		}
	}
	return out
}
