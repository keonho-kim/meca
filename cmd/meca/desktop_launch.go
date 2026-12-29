//go:build !desktop

// Purpose: Start only the desktop companion bundled alongside this trusted executable.
// Pattern: Native launcher.
// Usage: The regular CLI delegates --desktop before opening sessions or model resources.
// Related: cmd/meca/main.go, scripts/build-desktop.sh.
package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/keonho-kim/meca/internal/commands/startup"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const desktopBuild = false

func startDesktop(_ context.Context, mode startup.Mode, _ string, _ time.Time) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	self, err = filepath.EvalSymlinks(self)
	if err != nil {
		return err
	}
	name := "meca-desktop"
	switch runtime.GOOS {
	case "darwin":
		name = "MECA.app/Contents/MacOS/MECA"
	case "windows":
		name = "meca-desktop.exe"
	}
	app := filepath.Join(filepath.Dir(self), name)
	if _, err = os.Stat(app); os.IsNotExist(err) {
		return fault.Errorf(diag.DesktopMissing)
	}
	cmd := exec.Command(app, mode.Project, "--desktop")
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
