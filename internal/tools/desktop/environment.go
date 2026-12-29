// Purpose: Own exactly the application and display resources created by one executor.
// Pattern: Reverse-order resource lifetime with a private helper environment.
// Usage: Session starts the platform adapter once and closes it on all exit paths.
// Related: internal/tools/desktop/session.go, internal/tools/desktop/environment_linux.go.
package desktop

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type environment struct {
	dir, helper, mode string
	env               []string
	pid               int
	cleanup           []func() error
	guest             string
	desktopName       string
}

func inherited(keys ...string) []string {
	var env []string
	for _, key := range keys {
		if v, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+v)
		}
	}
	return env
}

func (e *environment) init(ctx context.Context) error {
	e.env = inherited("PATH", "LANG", "LC_ALL", "SystemRoot", "WINDIR", "ComSpec", "PATHEXT")
	if e.mode == "xvfb" {
		e.env = append(e.env, "HOME="+e.dir, "TMPDIR="+e.dir, "XDG_RUNTIME_DIR="+e.dir, "GDK_BACKEND=x11", "QT_QPA_PLATFORM=xcb")
	} else {
		e.env = append(e.env, inherited("HOME", "USER", "LOGNAME", "TMP", "TEMP", "TMPDIR", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "PROGRAMDATA", "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR", "XDG_SESSION_TYPE")...)
	}
	if e.mode == "host" || (e.mode == "project" && runtime.GOOS != "linux") {
		return nil
	}
	return e.prepare(ctx)
}

func (e *environment) launch(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.guest != "" {
		return e.guestLaunch(ctx, path)
	}
	path, err := appPath(ctx, path)
	if err != nil {
		return err
	}
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	// Keep tool state and the app's disposable data in separate trees.
	scratch := filepath.Join(e.dir, "application")
	if err := os.Mkdir(scratch, 0700); err != nil {
		return err
	}
	cmd.Env = append(e.env, "MECA_SCRATCH="+scratch)
	if runtime.GOOS == "windows" {
		cmd.Env = append(cmd.Env, "WEBVIEW2_USER_DATA_FOLDER="+filepath.Join(scratch, "webview"))
	}
	if err := e.start(cmd); err != nil {
		return err
	}
	if cmd.Process != nil {
		e.pid = cmd.Process.Pid
	}
	return nil
}

func (e *environment) close() error {
	var err error
	for i := len(e.cleanup) - 1; i >= 0; i-- {
		err = errors.Join(err, e.cleanup[i]())
	}
	e.cleanup = nil
	return errors.Join(err, os.RemoveAll(e.dir))
}

func (e *environment) command(ctx context.Context, args ...string) *exec.Cmd {
	if e.guest != "" {
		args = append([]string{"sandbox", "exec", e.guest, "--"}, args...)
	}
	cmd := exec.CommandContext(ctx, e.helper, args...)
	cmd.Dir = e.dir
	cmd.Env = e.env
	if e.guest == "" {
		cmd.Env = append(e.env, "AGENT_DESKTOP_HOME="+filepath.Join(e.dir, "state"))
		if e.mode == "xvfb" {
			cmd.Env = append(cmd.Env, "AGENT_DESKTOP_SANDBOX_GUEST=1")
		}
	}
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

// Sandbox names are assigned by MECA and never supplied by a tool call.
func (e *environment) guestLaunch(ctx context.Context, path string) error {
	if !strings.HasSuffix(path, ".app") {
		return fault.Errorf(diag.DesktopPath)
	}
	return e.stageGuestApp(ctx, path)
}
