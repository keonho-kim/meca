//go:build !windows

// Purpose: Verify POSIX profile ownership on reinstall and removal.
// Pattern: Build-selected platform adapter.
// Usage: Exercises a real POSIX login path.
// Related: internal/commands/install/shell.go.
package install

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestUninstallAfterReinstallPreservesShellSettings(t *testing.T) {
	o := options(t, "/bin/sh")
	profile := filepath.Join(o.Home, ".profile")
	original, added := "export EDITOR=vim", "\nexport PAGER=less\n"
	if err := os.WriteFile(profile, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(profile, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := file.WriteString(added)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		t.Fatal(err)
	}
	result, err := Install(t.Context(), o)
	if err != nil || !result.PathMissing || result.Binary != BinaryPath(o.Home) {
		t.Fatalf("reinstall: %+v %v", result, err)
	}
	command := exec.CommandContext(t.Context(), "/bin/sh", "-ec", `. "$HOME/.profile"; printf '%s\n' "$PATH"`)
	command.Env = []string{"HOME=" + o.Home, "PATH=" + o.Path}
	output, err := command.CombinedOutput()
	if want := filepath.Dir(result.Binary) + ":" + o.Path + "\n"; err != nil || string(output) != want {
		t.Fatalf("shell PATH after reinstall: %q %v", output, err)
	}
	if err := Uninstall(t.Context(), o.Home); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(o.Home, ".meca"), BinaryPath(o.Home)} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("installation was not removed at %s: %v", path, err)
		}
	}
	if body, err := os.ReadFile(profile); err != nil || string(body) != original+added {
		t.Fatalf("user shell settings changed: %q %v", body, err)
	}
	if err := Uninstall(t.Context(), o.Home); err != nil {
		t.Fatalf("repeat uninstall: %v", err)
	}
}
