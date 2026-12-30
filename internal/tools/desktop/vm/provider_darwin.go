// Purpose: Use the pinned macOS provider protocol for both setup and disposable clones.
// Pattern: Native adapter with a private environment and a bounded control channel.
// Usage: Only validated setup transitions and owned session actions reach this boundary.
// Related: internal/tools/desktop/vm/install_darwin.go, internal/tools/desktop/environment_darwin.go.
package vm

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/platform"
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/tools/desktop/bundle"
)

type backend struct {
	dir, helper, sandbox string
}

func provider(state string) backend {
	return backend{
		dir:    filepath.Join(state, "desktop-vm", providerRevision),
		helper: bundle.Path(state),
	}
}

func (p backend) command(ctx context.Context, verb string, args ...string) *exec.Cmd {
	script := filepath.Join(p.dir, "provider.sh")
	cmd := exec.CommandContext(ctx, "/bin/sh", script, verb)
	cmd.Env = append(platform.Inherit(nil, "HOME", "USER", "LOGNAME", "TMPDIR"), "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "AD_PROVIDER_DIR="+p.dir, "AD_BINARY="+p.helper, "VMHOST="+filepath.Join(p.dir, "build", "vmhost"))
	if p.sandbox != "" {
		name := filepath.Base(p.sandbox)
		cmd.Env = append(cmd.Env, "AD_SANDBOX_DIR="+p.sandbox, "AD_SANDBOX_NAME="+name)
		cmd.Args = append(cmd.Args, name)
	}
	cmd.Args = append(cmd.Args, args...)
	cmd.Dir = p.dir
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

func (p *Guest) Command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := p.command(ctx, "exec", "--")
	cmd.Args = append(cmd.Args, args...)
	return cmd
}

func (p backend) control(ctx context.Context, verb string, settings ...string) (string, error) {
	cmd := p.command(ctx, verb)
	cmd.Env = append(cmd.Env, settings...)
	out := &surface.Output{Limit: 16 << 10}
	cmd.Stdout = out
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	var reply struct {
		OK    bool
		State string
	}
	if err != nil || json.Unmarshal(out.Bytes(), &reply) != nil || !reply.OK || reply.State == "" {
		return "", fault.Errorf(diag.DesktopVM)
	}
	return reply.State, nil
}
