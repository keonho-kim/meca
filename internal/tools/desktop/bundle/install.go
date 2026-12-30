// Purpose: Install the pinned native agent-desktop distribution and required sidecar.
// Pattern: Atomic publication with archive and executable integrity checks.
// Usage: Explicit desktop selections and VM prerequisites. Workers verify on first use.
// Related: internal/nativeruntime/download.go, cmd/meca/install.go.
package bundle

import (
	"archive/tar"
	"compress/gzip"
	"context"
	_ "embed"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/nativeruntime"
	"github.com/keonho-kim/meca/internal/streamio"
)

//go:embed agent-desktop.LICENSE
var license []byte

const version = "v1.4.1"
const helperName = "agent-desktop" + nativeruntime.Suffix

type asset struct{ target, archive, exe, helper, sidecar string }

var assets = map[string]asset{
	"darwin/arm64":  {"aarch64-apple-darwin", "2954c39e95c9091092f3a7422be3c996cb272022dcc4e1bbe4ebb2263f61c038", "be27bc095b059e6214b17eb81f0caac1547ff6a523a805dd6c98117b273696ca", "agent-desktop-macos-helper", "e140f59473406a56dda02a81921171df4b8b7cd49bb1b983f38e95eeae32d30d"},
	"linux/arm64":   {"aarch64-unknown-linux-gnu", "f249f9fe0ed4018eca51803b10d59a97daf9187c18c86d6b7d395b39f7dadc06", "95559a1c18bd18a6b7474e057c90182eef3bc69ab623f21b8642e324751a7f7a", "agent-desktop-linux-clipboard-owner", "b21bcff8474dc74861ce8f66aecbc8c5b6b8b9b7639fa21a2e462fff6ed2df5e"},
	"linux/amd64":   {"x86_64-unknown-linux-gnu", "c23fe4e4bcc59dc3775482a623c73c7984c62b2f8dd0ffdec0a92e6bebff6605", "61f4dd15c39f6532d4ae3eba46b36d8d98b3c910f9d0343533283697691180fb", "agent-desktop-linux-clipboard-owner", "0c4fc0496ecd38701068edc269b4438e64611ca60316f006006b048aa4057da3"},
	"windows/amd64": {"x86_64-pc-windows-msvc", "6eedf935ad62b73bd8fe2ce029d870694455f9a0b26bc5a548d4e0eebf8a0f7d", "48a53a92809ea506985ae67d3961327474670964899307e0657ca65ae811192c", "", ""},
}
var distribution = assets[runtime.GOOS+"/"+runtime.GOARCH]
var executable, companion nativeruntime.Verification

func (a asset) directory(state string) string {
	return filepath.Join(state, "desktop-runtime", version+"-"+a.target)
}

func Path(state string) string { return filepath.Join(distribution.directory(state), helperName) }

func Available(state string) bool {
	if state == "" || distribution.target == "" {
		return false
	}
	info, err := os.Lstat(Path(state))
	return err == nil && info.Mode().IsRegular()
}

func WriteLicense(dir string) error {
	return os.WriteFile(filepath.Join(dir, "LICENSE"), license, 0600)
}

func Verify(dir string) error { return distribution.verify(dir) }

func (a asset) verify(dir string) error {
	if a.target == "" {
		return fault.Errorf(diag.DesktopUnsupported)
	}
	if err := executable.Check(filepath.Join(dir, helperName), a.exe); err != nil {
		return err
	}
	if a.helper != "" {
		return companion.Check(filepath.Join(dir, a.helper), a.sidecar)
	}
	return nil
}

func Install(ctx context.Context, state string) (string, error) {
	return distribution.install(ctx, state, nativeruntime.DownloadClient())
}

func (a asset) install(ctx context.Context, state string, client *http.Client) (string, error) {
	if a.target == "" {
		return "", fault.Errorf(diag.DesktopUnsupported)
	}
	dest := a.directory(state)
	dir := filepath.Dir(dest)
	root, err := statefs.OpenLocked(ctx, dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	path := filepath.Join(dest, helperName)
	if info, check := os.Lstat(dest); !errors.Is(check, os.ErrNotExist) {
		if check != nil {
			return "", check
		}
		if !info.IsDir() {
			return "", fault.Errorf(diag.RuntimeIntegrity)
		}
		return path, a.verify(dest)
	}
	tmp, err := os.MkdirTemp(dir, ".stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, "archive")
	url := "https://github.com/vercel-labs/agent-desktop/releases/download/" + version + "/agent-desktop-" + version + "-" + a.target + ".tar.gz"
	if err := nativeruntime.Download(ctx, client, url, a.archive, archive); err != nil {
		return "", err
	}
	if err := a.unpack(ctx, tmp, archive); err != nil {
		return "", err
	}
	if err := os.Remove(archive); err != nil {
		return "", err
	}
	if err := WriteLicense(tmp); err != nil {
		return "", err
	}
	if err := a.verify(tmp); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return path, os.Rename(tmp, dest)
}

func (a asset) unpack(ctx context.Context, dir, archive string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer g.Close()
	tr := tar.NewReader(g)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg || h.Size > 64<<20 || h.Name == "" || (h.Name != helperName && h.Name != a.helper) {
			return fault.Errorf(diag.RuntimeIntegrity)
		}
		out, err := os.OpenFile(filepath.Join(dir, h.Name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, streamio.Reader{Context: ctx, Source: tr})
		if err = errors.Join(err, out.Close()); err != nil {
			return err
		}
	}
}
