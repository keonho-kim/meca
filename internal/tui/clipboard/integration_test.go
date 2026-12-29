//go:build linux

// Purpose: Verify real native Linux and simulated Windows clipboard paths against an explicit fixture.
// Pattern: Opt-in isolated display and subprocess integration tests.
// Usage: Set MECA_CLIPBOARD_FIXTURE only inside the private Linux display test container.
// Related: internal/tui/clipboard/reader.go, internal/tui/clipboard/process.go.
package clipboard

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	native "golang.design/x/clipboard"
)

func TestFixtureNativeClipboard(t *testing.T) {
	path := os.Getenv("MECA_CLIPBOARD_FIXTURE")
	if path == "" || runtime.GOOS != "linux" {
		t.Skip("isolated Linux clipboard fixture required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	value, err := ReadImage(ctx)
	if err != nil || !bytes.Equal(value.Data, data) {
		t.Fatal("native raster snapshot mismatch", err)
	}
	if len(data) > 1024 {
		if _, err := native.ReadImage(ctx, 1024); !errors.Is(err, native.ErrImageLimit) {
			t.Fatal("native input limit not enforced", err)
		}
	}
}

// The existing fixture guard keeps real clipboard writes out of normal test runs.
func TestFixtureTextCopy(t *testing.T) {
	if os.Getenv("MECA_CLIPBOARD_FIXTURE") == "" {
		t.Skip("isolated display required")
	}
	for _, backend := range []string{"desktop", "bundled"} {
		t.Run(backend, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			reader := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-o")
			if os.Getenv("WAYLAND_DISPLAY") != "" {
				reader = exec.CommandContext(ctx, "wl-paste", "--no-newline")
			}
			reader.Env = os.Environ()
			if backend == "bundled" {
				t.Setenv("PATH", t.TempDir())
			}
			const text = "한글 🦊\n  é  "
			if err := WriteText(ctx, text); err != nil {
				t.Fatal(err)
			}
			got, err := reader.Output()
			if err != nil || string(got) != text {
				t.Fatalf("clipboard mismatch %q, %v", got, err)
			}
		})
	}
}

func TestFixtureWSLClipboard(t *testing.T) {
	if os.Getenv("MECA_CLIPBOARD_FIXTURE") == "" || runtime.GOOS != "linux" {
		t.Skip("isolated Linux fixture required")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = -NoProfile ] && [ "$2" = -NonInteractive ] && [ "$3" = -STA ] && [ "$4" = -Command ] || exit 1
if [ "$MECA_TEST_COPY" ]; then
  [ "$#" = 5 ] || exit 1
  exec /bin/cat > "$MECA_TEST_COPY"
fi
exec "$MECA_TEST_CLIPBOARD_EXE" -test.run=^TestClipboardProcessHelper$
`
	if err = os.WriteFile(filepath.Join(dir, "powershell.exe"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("WSL_DISTRO_NAME", "IsolatedFixture")
	// Keep the X11 fixture live. WSL must return the Windows capture even
	// when the Linux display holds a different image.
	t.Setenv("MECA_TEST_CLIPBOARD_EXE", exe)
	t.Setenv("MECA_TEST_CLIPBOARD_PROCESS", "png")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	value, err := ReadImage(ctx)
	if err != nil || !bytes.Equal(value.Data, fixturePNG(t)) {
		t.Fatal("WSL raster bridge mismatch", err)
	}
	t.Setenv("MECA_TEST_CLIPBOARD_PROCESS", "empty")
	if _, err = ReadImage(ctx); err == nil {
		t.Fatal("empty Windows clipboard attached the unrelated Linux selection")
	}

	out := filepath.Join(dir, "copied")
	t.Setenv("MECA_TEST_COPY", out)
	const text = "  안녕하세요 🧪\n'$value' | \"example\"  "
	if err := WriteText(ctx, text); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != text {
		t.Fatal("incorrect Windows clipboard input", err)
	}
}
