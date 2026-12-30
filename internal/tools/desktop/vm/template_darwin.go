// Purpose: Provision one persistent, manually approved macOS template and store opt-in separately.
// Pattern: Guarded transitions over provider state under a cross-process setup lease.
// Usage: A CLI or trusted desktop window requests one step at a time. No automatic boot.
// Related: internal/tools/desktop/vm/provider_darwin.go, internal/tools/desktop/vm/meca-setup.sh.
package vm

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const managedMode = "macos:meca-base"

//go:embed meca-setup.sh
var guestSetup []byte

func managedProvider(state string) backend {
	p := provider(state)
	p.sandbox = filepath.Join(filepath.Dir(p.dir), "sandboxes", "meca-base")
	return p
}

func enabled(dir string) bool {
	// A damaged or unreadable preference must never silently switch a workload to the host.
	_, err := os.Lstat(filepath.Join(dir, "enabled"))
	return !errors.Is(err, os.ErrNotExist)
}

func Mode(state string) string {
	if mode := os.Getenv("MECA_DESKTOP"); mode != "" {
		return mode
	}
	if state != "" && enabled(filepath.Join(state, "desktop-vm")) {
		return managedMode
	}
	return ""
}

func Inspect(ctx context.Context, state string) Status {
	p := managedProvider(state)
	info := Status{Phase: "unavailable", Enabled: enabled(filepath.Dir(p.dir)), Override: os.Getenv("MECA_DESKTOP") != ""}
	if p.verify(ctx) == nil {
		if phase, err := p.phase(ctx); err == nil {
			info.Phase = phase
		}
	}
	return info
}

func (p backend) phase(ctx context.Context) (string, error) {
	if _, err := os.Lstat(filepath.Join(p.sandbox, "vm")); errors.Is(err, os.ErrNotExist) {
		return "installed", nil
	}
	state, err := p.control(ctx, "status")
	if err != nil {
		return "", err
	}
	if state == "stopped" && approved(p.sandbox) {
		return "ready", nil
	}
	if state == "needs_setup" && approvedKey(p.sandbox) {
		return "permission", nil
	}
	return state, nil
}

func approvedKey(box string) bool {
	// Read only the approval record, never expose it in the inventory.
	path := filepath.Join(box, "vm", "agent.pub")
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() || fi.Size() > 128 {
		return false
	}
	record, err := os.ReadFile(path)
	key, found := strings.CutPrefix(strings.TrimSpace(string(record)), "approved-v2:")
	return err == nil && found && ValidAction("approve", key)
}

func approved(box string) bool {
	fi, err := os.Lstat(filepath.Join(box, "setup_done"))
	return err == nil && fi.Mode().IsRegular() && approvedKey(box)
}

func Configure(ctx context.Context, state, action, key string) error {
	if !ValidAction(action, key) || state == "" {
		return fault.Errorf(diag.DesktopUnsupported)
	}
	p := managedProvider(state)
	lock, err := statefs.OpenLocked(ctx, filepath.Dir(p.dir))
	if err != nil {
		return err
	}
	defer lock.Close()
	if action == "disable" {
		err := lock.Remove("enabled")
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if os.Getenv("MECA_DESKTOP") != "" {
		return fault.Errorf(diag.DesktopUnsupported)
	}
	if !Installed(state) {
		return fault.Errorf(diag.DesktopVMSetup)
	}
	if err := p.verify(ctx); err != nil {
		return err
	}
	return p.apply(ctx, lock, action, key)
}

func (p backend) apply(ctx context.Context, lock *statefs.LockedRoot, action, key string) error {
	phase, err := p.phase(ctx)
	if err != nil {
		return err
	}
	switch {
	case action == "create" && phase == "installed":
		if err := lock.MkdirAll("sandboxes/meca-base", 0700); err != nil {
			return err
		}
		_, err = p.control(ctx, "create", "AD_SET_IPSW=latest")
	case action == "open" && (phase == "stopped" || phase == "ready") && !enabled(filepath.Dir(p.dir)):
		share, err := os.OpenRoot(filepath.Join(p.sandbox, "vm", "share"))
		if err != nil {
			return err
		}
		defer share.Close()
		if err := statefs.Replace(share, "meca-setup.sh", guestSetup); err != nil {
			return err
		}
		if err := share.Chmod("meca-setup.sh", 0755); err != nil {
			return err
		}
		_, err = p.control(ctx, "start", "AD_SET_WINDOW=on")
		return err
	case action == "approve" && phase == "needs_setup":
		_, err = p.control(ctx, "start", "AD_SET_AGENT_KEY="+key)
	case action == "stop" && (phase == "running" || phase == "permission" || phase == "needs_setup"):
		_, err = p.control(ctx, "stop")
	case action == "enable" && phase == "ready":
		return statefs.Replace(lock.Root, "enabled", nil)
	default:
		return fault.Errorf(diag.DesktopVM)
	}
	return err
}
