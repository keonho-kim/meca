// Purpose: Stage and bind a project application in the host or an isolated guest.
// Pattern: Owned guest lifecycle over agent-desktop's macOS sandbox provider.
// Usage: Use the enabled template or an explicitly named external base.
// Related: internal/tools/desktop/environment.go, docs/desktop-tools.md.
package desktop

import (
	"context"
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
	"github.com/keonho-kim/meca/internal/tools/desktop/vm"
)

func (e *environment) prepare(ctx context.Context) error {
	guest, err := vm.Start(ctx, e.state, e.mode)
	if err != nil {
		return err
	}
	e.cleanup = append(e.cleanup, guest.Close)
	e.attachGuest(guest.Share, guest.Command)
	return nil
}

func (e *environment) attachGuest(share string, command func(context.Context, ...string) *exec.Cmd) {
	e.guest = &guestRuntime{
		command: command,
		launch: func(ctx context.Context, path string) error {
			return e.stageGuestApp(ctx, share, path)
		},
	}
}

func (e *environment) stageGuestApp(ctx context.Context, share, path string) error {
	if !strings.HasSuffix(path, ".app") {
		return fault.Errorf(diag.DesktopPath)
	}
	if _, err := ExecutablePath(ctx, path); err != nil {
		return err
	}
	// Keep bundle names separate from helper files at the share root.
	for _, dir := range []string{filepath.Dir(share), share} {
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return fault.Errorf(diag.DesktopVM)
		}
	}
	// The macOS adapter accepts an app name or bundle ID, never a path.
	// The template launcher has exactly one fixed input in this clone.
	staging := filepath.Join(share, "meca")
	if err := os.Mkdir(staging, 0700); err != nil {
		return fault.Errorf(diag.DesktopVM)
	}
	staging, err := filepath.EvalSymlinks(staging)
	if err != nil {
		return err
	}
	staged := filepath.Join(staging, "Project.app")
	copyApp := exec.CommandContext(ctx, "/usr/bin/ditto", path, staged)
	copyApp.Env = e.env
	if err := copyApp.Run(); err != nil {
		return err
	}
	if _, err := ExecutablePath(ctx, staged); err != nil {
		return err
	}
	id, err := bundleField(ctx, staged, "CFBundleIdentifier")
	if err != nil || len(id) == 0 || id[0] == '-' || strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789.-") != "" {
		return fault.Errorf(diag.DesktopPath)
	}
	// Refuse any preexisting instance. The launcher's PID is never used
	// to select a target or to route actions to an existing application.
	find := func() (int, error) {
		var result struct {
			Apps []struct {
				PID int
				ID  string `json:"bundle_id"`
			}
		}
		if err := e.invoke(ctx, e.command(ctx, "list-apps", "--app", id), "list-apps", &result); err != nil {
			return 0, err
		}
		if len(result.Apps) == 0 {
			return 0, nil
		}
		if len(result.Apps) != 1 || result.Apps[0].ID != id || result.Apps[0].PID < 1 {
			return 0, fault.Errorf(diag.DesktopVM)
		}
		return result.Apps[0].PID, nil
	}
	if pid, err := find(); err != nil || pid != 0 {
		return errors.Join(err, fault.Errorf(diag.DesktopVM))
	}
	if err := e.invoke(ctx, e.command(ctx, "launch", "--no-attach", "MECA Guest"), "launch", nil); err != nil {
		return errors.Join(err, fault.Errorf(diag.DesktopVM))
	}
	until := time.Now().Add(10 * time.Second)
	for {
		pid, err := find()
		if err != nil {
			return err
		}
		if pid > 0 {
			e.pid = pid
			return nil
		}
		if time.Now().After(until) {
			return fault.Errorf(diag.DesktopVM)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

// ExecutablePath resolves CFBundleExecutable locally. Launching the binary directly prevents
// Launch Services from reusing and later closing a user's existing instance.
func ExecutablePath(ctx context.Context, path string) (string, error) {
	if !strings.HasSuffix(path, ".app") {
		return path, nil
	}
	name, err := bundleField(ctx, path, "CFBundleExecutable")
	if err != nil {
		return "", err
	}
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

func bundleField(ctx context.Context, path, field string) (string, error) {
	plist, err := filepath.EvalSymlinks(filepath.Join(path, "Contents", "Info.plist"))
	if err != nil || !strings.HasPrefix(plist, path+"/") {
		return "", fault.Errorf(diag.DesktopPath)
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", field, "raw", "-o", "-", plist)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	out := &surface.Output{Limit: 4096}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return "", fault.Errorf(diag.DesktopPath)
	}
	return strings.TrimSpace(string(out.Bytes())), nil
}
