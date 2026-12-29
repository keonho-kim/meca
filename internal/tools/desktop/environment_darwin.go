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
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func (e *environment) prepare(ctx context.Context) error {
	base, ok := strings.CutPrefix(e.mode, "macos:")
	if !ok || base == "" || strings.Trim(base, "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_-") != "" {
		return fault.Errorf(diag.DesktopUnsupported)
	}
	name := "meca-" + strings.ToLower(rand.Text())
	control := func(ctx context.Context, verb string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, e.helper, append([]string{"sandbox", verb, name}, args...)...)
		cmd.Env = e.env
		cmd.Dir = e.dir
		cmd.WaitDelay = 2 * time.Second
		var data struct{ State string }
		err := e.invoke(ctx, cmd, "sandbox", &data)
		return data.State, err
	}
	if _, err := control(ctx, "create", "--provider", "macos", "--set", "from="+base); err != nil {
		return err
	}
	e.cleanup = append(e.cleanup, func() error {
		shutdown, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_, stop := control(shutdown, "stop")
		_, remove := control(shutdown, "rm")
		return errors.Join(stop, remove)
	})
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
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	// Each clone owns its read-only guest share. Do not copy a checkout,
	// profiles, arbitrary sibling files or credentials into it.
	share := filepath.Join(home, ".agent-desktop", "sandboxes", e.guest, "vm", "share")
	if info, err := os.Lstat(share); err != nil || !info.IsDir() {
		return fault.Errorf(diag.DesktopVM)
	}
	name := filepath.Base(path)
	copyApp := exec.CommandContext(ctx, "/usr/bin/ditto", path, filepath.Join(share, name))
	copyApp.Env = e.env
	if err := copyApp.Run(); err != nil {
		return err
	}
	var result struct{ PID int }
	err = e.invoke(ctx, e.command(ctx, "launch", "--no-attach", filepath.Join("/Volumes/My Shared Files", name)), "launch", &result)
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
	cmd := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", "CFBundleExecutable", "raw", "-o", "-", filepath.Join(path, "Contents", "Info.plist"))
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
	return exe, nil
}
