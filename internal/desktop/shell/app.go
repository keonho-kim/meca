//go:build desktop

// Purpose: Own the native event loop and the lifetime of one MECA desktop instance.
// Pattern: Presentation adapter.
// Usage: cmd/meca invokes Run on the main thread once the local server is listening.
// Related: internal/desktop/shell/windows.go, internal/serverapi/desktop.go.
package shell

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/keonho-kim/meca/internal/desktop/folderpicker"
	"github.com/keonho-kim/meca/internal/serverapi"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed icon.png
var icon []byte

type Shell struct {
	Access   serverapi.Desktop
	app      *application.App
	origin   string
	active   func() int
	prefs    preferences
	alerts   alerts
	quitting atomic.Bool
	asking   atomic.Bool
}

func New(state string) *Shell {
	s := &Shell{}
	s.prefs.state = state
	s.Access.Theme = s.prefs.theme
	s.Access.SetTheme = s.prefs.setTheme
	s.app = application.New(application.Options{
		Name: "MECA", Description: "The Coding Agent", Icon: icon,
		DisableDefaultSignalHandler: true,
		Assets:                      application.AssetOptions{Handler: http.NotFoundHandler(), DisableLogging: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               fmt.Sprintf("com.keonhokim.meca.x%.10x", sha256.Sum256([]byte(state))),
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) { s.show() },
		},
		Mac:        application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: false},
		ShouldQuit: s.canQuit,
	})
	s.Access.OpenLink = s.app.Browser.OpenURL
	s.Access.Reveal = func(path string) error {
		switch runtime.GOOS {
		case "darwin":
			return exec.Command("/usr/bin/open", "-R", path).Run()
		case "windows":
			cmd := exec.Command("explorer.exe", "/select,", path)
			if err := cmd.Start(); err != nil {
				return err
			}
			return cmd.Process.Release()
		default:
			return s.app.Browser.OpenFile(filepath.Dir(path))
		}
	}
	return s
}

func (s *Shell) PickFolder(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path, err := s.app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true).SetTitle("Open Workspace").PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return folderpicker.SelectedFolder(path)
}

func (s *Shell) Run(ctx context.Context, origin string, active func() int, stop func()) error {
	s.prefs.load()
	restoreAlerts := s.prefs.Notifications
	s.origin, s.active = origin, active
	s.app.OnShutdown(func() {
		s.quitting.Store(true)
		for _, w := range s.app.Window.GetAll() {
			if !w.IsMinimised() && !w.IsMaximised() && !w.IsFullscreen() {
				s.prefs.saveBounds(w.Bounds())
				break
			}
		}
		stop()
		s.alerts.close()
	})
	s.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if ctx.Err() != nil {
			s.quit()
			return
		}
		if restoreAlerts {
			s.notifications(true, false)
		}
	})
	if runtime.GOOS == "darwin" {
		s.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { s.show() })
	}
	s.menu()
	s.window(true)
	end := context.AfterFunc(ctx, func() {
		if !s.quitting.Load() {
			s.quit()
		}
	})
	defer end()
	return s.app.Run()
}

func (s *Shell) quit() {
	s.quitting.Store(true)
	s.app.Quit()
}

func (s *Shell) canQuit() bool {
	if s.quitting.Load() {
		return true
	}
	if s.active != nil && s.active() > 0 {
		if s.asking.CompareAndSwap(false, true) {
			d := s.app.Dialog.Question().SetTitle("Quit MECA?").SetMessage("Running tasks will be interrupted. Keep MECA open to let them finish.")
			d.AddButton("Keep Running").SetAsDefault().SetAsCancel().OnClick(func() { s.asking.Store(false) })
			d.AddButton("Quit").OnClick(s.quit)
			d.Show()
		}
		return false
	}
	s.quitting.Store(true)
	return true
}
