//go:build linux

// Purpose: Verify native image reads and text copy against a private Linux display.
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
	"testing"
	"time"

	native "golang.design/x/clipboard"
)

func TestFixtureNativeClipboard(t *testing.T) {
	path := os.Getenv("MECA_CLIPBOARD_FIXTURE")
	if path == "" {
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
