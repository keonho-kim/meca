//go:build desktop

// Purpose: Share the authenticated application across independent WebView windows.
// Pattern: Native window and menu controller.
// Usage: Shell creates the first window and the system tray before entering Run.
// Related: internal/desktop/shell/app.go, internal/desktop/shell/preferences.go.
package shell

import (
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func (s *Shell) show() {
	if s.quitting.Load() {
		return
	}
	if windows := s.app.Window.GetAll(); len(windows) > 0 {
		w := windows[0]
		if w.IsMinimised() {
			w.Restore()
		}
		w.Show().Focus()
	}
}

func (s *Shell) window(first bool) {
	if s.quitting.Load() {
		return
	}
	opts := application.WebviewWindowOptions{
		Title: "MECA", Width: 1200, Height: 820, MinWidth: 400, MinHeight: 420,
		URL: s.Access.LaunchURL(s.origin, true),
	}
	if first {
		s.prefs.restore(&opts)
	}
	w := s.app.Window.NewWithOptions(opts)
	remember := func() {
		if !w.IsMaximised() && !w.IsFullscreen() && !w.IsMinimised() {
			s.prefs.saveBounds(w.Bounds())
		}
	}
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if s.quitting.Load() {
			return
		}
		if len(s.app.Window.GetAll()) > 1 {
			return
		}
		remember()
		if s.active() > 0 || runtime.GOOS == "darwin" {
			e.Cancel()
			if runtime.GOOS == "linux" {
				w.Minimise()
			} else {
				w.Hide()
			}
		}
	})
	w.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		if !s.quitting.Load() && len(s.app.Window.GetAll()) == 1 {
			remember()
		}
	})
	if first {
		event := events.Common.WindowShow
		if runtime.GOOS == "darwin" {
			event = events.Mac.WebViewDidFinishNavigation
		}
		restore := sync.OnceFunc(func() {
			// The constructor takes content size on Cocoa. Bounds and SetBounds
			// both use the window frame, including the title bar.
			if opts.InitialPosition == application.WindowXY {
				w.SetBounds(application.Rect{X: opts.X, Y: opts.Y, Width: opts.Width, Height: opts.Height})
			}
			screens := s.app.Screen.GetAll()
			if len(screens) > 0 && !visible(w.Bounds(), screens) {
				w.Center()
			}
		})
		w.OnWindowEvent(event, func(*application.WindowEvent) { restore() })
	}
}

func (s *Shell) menu() {
	add := func(m *application.Menu, label string, fn func()) *application.MenuItem {
		return m.Add(label).OnClick(func(*application.Context) { fn() })
	}
	actions := func(m *application.Menu, keys bool) {
		add(m, "Show MECA", s.show)
		n := add(m, "New Window", func() { s.window(false) })
		b := add(m, "Open in Browser", func() {
			if err := s.app.Browser.OpenURL(s.Access.LaunchURL(s.origin, false)); err != nil {
				s.app.Dialog.Warning().SetMessage("Could not open the browser.").Show()
			}
		})
		if keys {
			n.SetAccelerator("CmdOrCtrl+n")
			b.SetAccelerator("CmdOrCtrl+Shift+b")
		}
		m.AddSeparator()
		add(m, "Enable Notifications", func() { s.notifications(true, true) })
		add(m, "Mute Notifications", func() { s.notifications(false, true) })
	}
	menu := s.app.Menu.New()
	if runtime.GOOS == "darwin" {
		menu.AddRole(application.AppMenu)
	}
	file := menu.AddSubmenu("File")
	actions(file, true)
	if runtime.GOOS != "darwin" {
		add(file, "Quit", s.app.Quit).SetAccelerator("Ctrl+q")
	}
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	s.app.Menu.Set(menu)

	tray := s.app.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip("MECA")
	list := s.app.Menu.New()
	actions(list, false)
	list.AddSeparator()
	add(list, "Quit MECA", s.app.Quit)
	tray.SetMenu(list)
}
