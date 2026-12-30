//go:build darwin || linux

// Purpose: Verify terminal copy routing without touching the user's real clipboard.
// Pattern: Isolated display helpers that accept text exclusively on stdin.
// Usage: Run go test ./internal/tui/clipboard -run TestDesktopCopyRouting.
// Related: internal/tui/clipboard/text_unix.go, internal/tui/clipboard/reader_test.go.
package clipboard

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopCopyRouting(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("CAPTURE", filepath.Join(dir, "copy"))
	const text = "-private selection\n한글 🙂"
	if err := writeDesktopText(t.Context(), text); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatal("headless copy", err)
	}
	for _, name := range []string{"wl-copy", "xclip", "xsel"} {
		script := "#!/bin/sh\nprintf '%s\\n' \"$*\" > \"$CAPTURE.args\"\n/bin/cat > \"$CAPTURE\"\n"
		if name == "xclip" {
			script = "#!/bin/sh\nexit 1\n"
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, display := range []string{"WAYLAND_DISPLAY", "DISPLAY"} {
		t.Run(display, func(t *testing.T) {
			t.Setenv(display, "fixture")
			target := filepath.Join(dir, display)
			t.Setenv("CAPTURE", target)
			if err := writeDesktopText(t.Context(), text); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(target)
			if err != nil || string(got) != text {
				t.Fatal("clipboard content changed", err)
			}
			args, err := os.ReadFile(target + ".args")
			if err != nil || strings.Contains(string(args), "private selection") {
				t.Fatal("text exposed as an argument", err)
			}
		})
	}
}
