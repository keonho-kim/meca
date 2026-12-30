// Purpose: Run a disposable, approved guest without mutating its source template.
// Pattern: Session-owned clone with rollback for partial creation and failed boots.
// Usage: Desktop environments bind the share and command after Start succeeds.
// Related: internal/tools/desktop/vm/provider_darwin.go, internal/tools/desktop/environment_darwin.go.
package vm

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Guest struct {
	backend
	Share   string
	started bool
}

func Start(ctx context.Context, state, mode string) (*Guest, error) {
	base, ok := strings.CutPrefix(mode, "macos:")
	if !ok || base == "" || len(base) > 32 || base[0] == '-' || strings.Trim(base, "0123456789abcdefghijklmnopqrstuvwxyz-") != "" {
		return nil, fault.Errorf(diag.DesktopUnsupported)
	}
	p := provider(state)
	if err := p.verify(ctx); err != nil {
		return nil, errors.Join(fault.Errorf(diag.DesktopVMSetup), err)
	}
	if mode == managedMode && os.Getenv("MECA_DESKTOP") == "" {
		p = managedProvider(state)
	} else {
		root, custom := os.LookupEnv("AGENT_DESKTOP_HOME")
		if !custom {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			root = filepath.Join(home, ".agent-desktop")
		}
		if !filepath.IsAbs(root) {
			return nil, fault.Errorf(diag.DesktopVM)
		}
		p.sandbox = filepath.Join(root, "sandboxes", base)
	}
	return p.clone(ctx)
}

func (p backend) clone(ctx context.Context) (_ *Guest, err error) {
	if !approved(p.sandbox) {
		return nil, fault.Errorf(diag.DesktopVM)
	}
	source := filepath.Base(p.sandbox)
	p.sandbox = filepath.Join(filepath.Dir(p.sandbox), "meca-"+strings.ToLower(rand.Text()))
	if err := os.Mkdir(p.sandbox, 0700); err != nil {
		return nil, err
	}
	guest := &Guest{backend: p, Share: filepath.Join(p.sandbox, "vm", "share")}
	defer func() {
		if err != nil {
			err = errors.Join(err, guest.Close())
		}
	}()
	if _, err := p.control(ctx, "create", "AD_SET_FROM="+source); err != nil {
		return nil, err
	}
	if !approved(p.sandbox) {
		return nil, fault.Errorf(diag.DesktopVM)
	}
	guest.started = true
	phase, err := p.control(ctx, "start")
	for err == nil && phase == "working" {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
		phase, err = p.control(ctx, "status")
	}
	if err != nil {
		return nil, err
	}
	if phase != "running" {
		return nil, fault.Errorf(diag.DesktopVM)
	}
	return guest, nil
}

func (g *Guest) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if g.started {
		if _, err := g.control(ctx, "stop"); err != nil {
			return err
		}
	}
	if _, err := g.control(ctx, "rm"); err != nil {
		return err
	}
	return os.RemoveAll(g.sandbox)
}
