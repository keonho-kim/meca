// Purpose: Install only the official provider and its signed Swift helpers, never a guest.
// Pattern: Revision-pinned sources with atomic publication outside the persistent template.
// Usage: The macos-vm extension installs after the native Agent Desktop package.
// Related: internal/tools/desktop/bundle/install.go, internal/tools/desktop/vm/provider_darwin.go.
package vm

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/nativeruntime"
	"github.com/keonho-kim/meca/internal/tools/desktop/bundle"
)

// This upstream revision requires human approval of the guest's public key.
const providerRevision = "433a9ca3624e44ebdd56827e9b5017fb19803a32"

var providerFiles = []struct{ name, digest string }{
	{"provider.sh", "b511b3fe44e796930c21ca2c17ac4c8a942c6ba6ffe197abcb2364b3ec1e373d"},
	{"guest-setup.sh", "d23e6f4e2c98d92c16d43712d7d15d0a13dcf650d1d3b333cf5595dfd37f3586"},
	{"guestagent.swift", "c61c8347b59ebaa3a9b0fade0bafbf816cb15dc52b84115f20bdac023cce8ecc"},
	{"vmhost.swift", "39eeddf9aa2f2e120555d88127be44a80de96a5b61cc17824383008041599578"},
	{"vm.entitlements", "5d95521eb14d3cce9af386b484a3c01d767df8681e56d277d999a8f2fa1aa85b"},
}

var checkProvider, checkGuest nativeruntime.Verification

func (p backend) verify(ctx context.Context) error {
	if fi, err := os.Lstat(p.dir); err != nil || !fi.IsDir() {
		return fault.Errorf(diag.DesktopVMSetup)
	}
	if err := bundle.Verify(filepath.Dir(p.helper)); err != nil {
		return err
	}
	if err := checkProvider.Check(filepath.Join(p.dir, providerFiles[0].name), providerFiles[0].digest); err != nil {
		return fault.Errorf(diag.DesktopVMIntegrity)
	}
	if err := checkGuest.Check(filepath.Join(p.dir, providerFiles[1].name), providerFiles[1].digest); err != nil {
		return fault.Errorf(diag.DesktopVMIntegrity)
	}
	// Locally built executables vary with the installed SDK. Check the signed
	// contents at the launch boundary, not on each guest interaction.
	cmd := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", filepath.Join(p.dir, "build", "vmhost"), filepath.Join(p.dir, "build", "agent-desktop-guest.app"))
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fault.Errorf(diag.DesktopVMIntegrity)
	}
	return nil
}

func Installed(state string) bool {
	if !Supported || state == "" {
		return false
	}
	dir := provider(state).dir
	for _, rel := range []string{"provider.sh", "build/vmhost", "build/agent-desktop-guest.app/Contents/MacOS/agent-desktop-guest"} {
		if info, err := os.Lstat(filepath.Join(dir, rel)); err != nil || !info.Mode().IsRegular() || info.Mode()&0100 == 0 {
			return false
		}
	}
	return true
}

func Install(ctx context.Context, state string) error {
	if !Supported || state == "" {
		return fault.Errorf(diag.DesktopUnsupported)
	}
	p := provider(state)
	parent := filepath.Dir(p.dir)
	lock, err := statefs.OpenLocked(ctx, parent)
	if err != nil {
		return err
	}
	defer lock.Close()
	if info, err := os.Lstat(p.dir); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fault.Errorf(diag.DesktopVMIntegrity)
		}
		if err := p.verify(ctx); err != nil {
			return err
		}
		if phase, err := p.control(ctx, "check"); err != nil || phase != "ready" {
			return fault.Errorf(diag.DesktopVMInstall)
		}
		return nil
	}
	tmp, err := os.MkdirTemp(parent, ".provider-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	client := nativeruntime.DownloadClient()
	const base = "https://raw.githubusercontent.com/vercel-labs/agent-desktop/" + providerRevision + "/providers/macos/"
	for _, file := range providerFiles {
		dest := filepath.Join(tmp, file.name)
		if err := nativeruntime.Download(ctx, client, base+file.name, file.digest, dest); err != nil {
			return err
		}
		if filepath.Ext(file.name) == ".sh" {
			if err := os.Chmod(dest, 0700); err != nil {
				return err
			}
		}
	}
	if err := bundle.WriteLicense(tmp); err != nil {
		return err
	}
	staging := p
	staging.dir = tmp
	if err := bundle.Verify(filepath.Dir(staging.helper)); err != nil {
		return err
	}
	if phase, err := staging.control(ctx, "install"); err != nil || phase != "ready" {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fault.Errorf(diag.DesktopVMInstall)
	}
	if err := staging.verify(ctx); err != nil {
		return err
	}
	return os.Rename(tmp, p.dir)
}
