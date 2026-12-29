// Purpose: Start a private app directly or clone a prepared Apple Silicon guest on demand.
// Pattern: Owned guest lifecycle over agent-desktop's macOS sandbox provider.
// Usage: MECA_DESKTOP=macos:<base> selects a stopped, user-provisioned template.
// Related: internal/tools/desktop/environment.go, docs/desktop-tools.md.
package desktop

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func (e *environment) prepare(ctx context.Context) error {
	base, ok := strings.CutPrefix(e.mode, "macos:")
	if !ok || base == "" || len(base) > 32 || base[0] == '-' || strings.Trim(base, "0123456789abcdefghijklmnopqrstuvwxyz-") != "" {
		return fault.Errorf(diag.DesktopUnsupported)
	}
	root, custom := os.LookupEnv("AGENT_DESKTOP_HOME")
	if custom {
		if !filepath.IsAbs(root) {
			return fault.Errorf(diag.DesktopVM)
		}
		e.env = append(e.env, "AGENT_DESKTOP_HOME="+root)
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		root = filepath.Join(home, ".agent-desktop")
	}
	name := "meca-" + strings.ToLower(rand.Text())
	clone := filepath.Join(root, "sandboxes", name)
	if _, err := os.Lstat(clone); !errors.Is(err, os.ErrNotExist) {
		return fault.Errorf(diag.DesktopVM)
	}
	control := func(ctx context.Context, verb string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, e.helper, append([]string{"sandbox", verb, name}, args...)...)
		cmd.Env = e.env
		cmd.Dir = e.dir
		cmd.WaitDelay = 2 * time.Second
		var data struct{ State string }
		err := e.invoke(ctx, cmd, "sandbox", &data)
		return data.State, err
	}
	// A provider may leave a partial clone on failure. Only the newly
	// allocated sandbox belongs to this invocation, never the template.
	_, createErr := control(ctx, "create", "--provider", "macos", "--set", "from="+base)
	if info, err := os.Lstat(clone); err != nil || !info.IsDir() {
		return errors.Join(createErr, fault.Errorf(diag.DesktopVM))
	}
	e.cleanup = append(e.cleanup, func() error {
		shutdown, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if createErr == nil {
			if _, err := control(shutdown, "stop"); err != nil {
				return err
			}
		}
		_, err := control(shutdown, "rm")
		return err
	})
	if createErr != nil {
		return createErr
	}
	e.share = filepath.Join(clone, "vm", "share")
	state, err := control(ctx, "start")
	for err == nil && state == "working" {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
		state, err = control(ctx, "status")
	}
	if err != nil {
		return err
	}
	if state != "running" {
		return fault.Errorf(diag.DesktopVM)
	}
	e.guest = name
	return nil
}

func (e *environment) stageGuestApp(ctx context.Context, path string) error {
	if !strings.HasSuffix(path, ".app") {
		return fault.Errorf(diag.DesktopPath)
	}
	if _, err := appPath(ctx, path); err != nil {
		return err
	}
	// Keep bundle names separate from helper files at the share root.
	for _, dir := range []string{filepath.Dir(e.share), e.share} {
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return fault.Errorf(diag.DesktopVM)
		}
	}
	staging, err := os.MkdirTemp(e.share, "application-")
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	copyApp := exec.CommandContext(ctx, "/usr/bin/ditto", path, filepath.Join(staging, name))
	copyApp.Env = e.env
	if err := copyApp.Run(); err != nil {
		return err
	}
	var result struct{ PID int }
	err = e.invoke(ctx, e.command(ctx, "launch", "--no-attach", filepath.Join("/Volumes/My Shared Files", filepath.Base(staging), name)), "launch", &result)
	if err != nil {
		return err
	}
	if result.PID <= 0 {
		return fault.Errorf(diag.DesktopVM)
	}
	e.pid = result.PID
	return nil
}

// Resolve CFBundleExecutable locally. Launching the binary directly prevents
// Launch Services from reusing and later closing a user's existing instance.
func appPath(ctx context.Context, path string) (string, error) {
	if !strings.HasSuffix(path, ".app") {
		return path, nil
	}
	plist, err := filepath.EvalSymlinks(filepath.Join(path, "Contents", "Info.plist"))
	if err != nil || !strings.HasPrefix(plist, path+"/") {
		return "", fault.Errorf(diag.DesktopPath)
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", "CFBundleExecutable", "raw", "-o", "-", plist)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	out := &surface.Output{Limit: 4096}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return "", fault.Errorf(diag.DesktopPath)
	}
	name := strings.TrimSpace(string(out.Bytes()))
	if !filepath.IsLocal(name) || filepath.Base(name) != name {
		return "", fault.Errorf(diag.DesktopPath)
	}
	exe, err := filepath.EvalSymlinks(filepath.Join(path, "Contents", "MacOS", name))
	if err != nil || !strings.HasPrefix(exe, path+"/") {
		return "", fault.Errorf(diag.DesktopPath)
	}
	if info, err := os.Stat(exe); err != nil || !filemeta.Executable(info) {
		return "", fault.Errorf(diag.DesktopPath)
	}
	return exe, nil
}
