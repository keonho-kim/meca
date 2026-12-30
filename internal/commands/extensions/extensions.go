// Purpose: Share extension selection, installation and status across local entry points.
// Pattern: Stateless use case over verified runtime installers.
// Usage: The CLI and native window install selected extensions. The terminal session only inspects Agent Browser.
// Related: internal/tools/desktop/setup.go, internal/tools/browser/install.go.
package extensions

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/browser"
	web "github.com/keonho-kim/meca/internal/tools/browser/runtime"
	"github.com/keonho-kim/meca/internal/tools/desktop"
	"github.com/keonho-kim/meca/internal/tools/desktop/bundle"
	"github.com/keonho-kim/meca/internal/tools/desktop/vm"
)

const (
	Missing      = "missing"
	Installed    = "installed"
	Disabled     = "disabled"
	Permission   = "permission"
	Dependencies = "dependencies"
	Unavailable  = "unavailable"
)

type Status struct {
	Items            []Item     `json:"items"`
	ScreenPermission bool       `json:"screenPermission,omitempty"`
	VM               *vm.Status `json:"vm,omitempty"`
}

func (s Status) State(id string) string {
	for _, item := range s.Items {
		if item.ID == id {
			return item.State
		}
	}
	return ""
}

// BrowserStatus does not inspect native desktop binaries or guest permissions.
func BrowserStatus(state string) Item {
	item := browserItem
	item.State = Missing
	if state != "" && web.Available(state) {
		item.State = Installed
	}
	return item
}

// Inventory performs no downloads or process launches.
func Inventory(state string) Status {
	s := Status{Items: catalog()}
	for i := range s.Items {
		item := &s.Items[i]
		item.State = Missing
		if state == "" {
			continue
		}
		switch item.ID {
		case Browser:
			*item = BrowserStatus(state)
		case Desktop:
			switch {
			case os.Getenv("MECA_DESKTOP") == "off":
				item.State = Disabled
			case bundle.Available(state):
				item.State = Installed
				if runtime.GOOS == "linux" && os.Getenv("MECA_DESKTOP") != "host" {
					for _, program := range []string{"Xvfb", "dbus-daemon"} {
						if _, err := exec.LookPath(program); err != nil {
							item.State = Dependencies
							break
						}
					}
				}
			}
		case MacOSVM:
			if vm.Installed(state) {
				item.State = Installed
			}
		}
	}
	return s
}

// Inspect checks the current launcher, never a permission remembered by a different one.
func Inspect(ctx context.Context, state string) Status {
	s := Inventory(state)
	for i := range s.Items {
		item := &s.Items[i]
		if item.State != Installed {
			continue
		}
		switch item.ID {
		case Desktop:
			access, screen, err := desktop.CheckAccess(ctx, state, false)
			if err != nil {
				item.State = Unavailable
			} else if !access {
				item.State = Permission
			}
			s.ScreenPermission = err == nil && !screen
		case MacOSVM:
			vm := vm.Inspect(ctx, state)
			s.VM = &vm
			if vm.Phase == "unavailable" {
				item.State = Unavailable
			}
		}
	}
	return s
}

// Result keeps native paths with the local installer. Only names of
// unsuccessful selections cross the UI boundary.
type Result struct {
	BrowserAgent, Chromium, DesktopAgent string
	VM                                   bool
	Failed                               []string
}

// Install finishes independent selections even when one download fails.
func Install(ctx context.Context, state string, names []string) (result Result, err error) {
	names = Resolve(names)
	if len(names) == 0 {
		return result, fault.Errorf(diag.StartupUsageMecaInstall)
	}
	for _, name := range names {
		if ctx.Err() != nil {
			return result, errors.Join(err, ctx.Err())
		}
		var cause error
		switch name {
		case Browser:
			var paths web.Paths
			paths, cause = browser.PrepareAndCheck(ctx, state)
			if cause == nil {
				result.BrowserAgent, result.Chromium = paths.Agent, paths.Browser
			}
		case Desktop:
			var path string
			path, cause = bundle.Install(ctx, state)
			if cause == nil {
				result.DesktopAgent = path
			}
		case MacOSVM:
			if result.DesktopAgent == "" {
				result.Failed = append(result.Failed, name)
				continue
			}
			cause = vm.Install(ctx, state)
			result.VM = cause == nil
		}
		if cause != nil {
			result.Failed = append(result.Failed, name)
			err = errors.Join(err, cause)
		}
	}
	return result, err
}
