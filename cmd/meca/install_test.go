// Purpose: Verify the built MECA command installs, recovers its receipt and cleanly removes its own state.
// Pattern: Temporary-home executable integration checks.
// Usage: go test ./cmd/meca -run TestInstallExecutable.
// Related: cmd/meca/executable_test.go, cmd/meca/install.go, internal/commands/install/binary.go.
package main

import (
	"context"
	"encoding/json"
	"github.com/keonho-kim/meca/internal/commands/install"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestInstallExecutable(t *testing.T) {
	binary, home := testExecutable(t), t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	profile := filepath.Join(home, ".profile")
	original := "export EDITOR=vi\n"
	if err := os.WriteFile(profile, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(program string, args ...string) string {
		t.Helper()
		command := exec.CommandContext(ctx, program, args...)
		command.Env = cliEnvironment(home)
		body, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s %v", args, body, err)
		}
		return string(body)
	}
	if output := run(binary, "install"); !strings.Contains(output, "MECA installed at") {
		t.Fatal("wrong installation identity:", output)
	}
	installed := install.BinaryPath(home)
	if output := run(installed, "--help"); !strings.Contains(output, "Usage: meca [path]") {
		t.Fatal("installed command did not run:", output)
	}
	body, err := os.ReadFile(profile)
	if err != nil || runtime.GOOS != "windows" && strings.Count(string(body), "# >>> meca PATH >>>") != 1 {
		t.Fatalf("MECA PATH registration: %s %v", body, err)
	}
	// An interrupted replacement may leave a stale receipt for a genuine MECA binary.
	receiptPath := filepath.Join(home, ".meca/installation.json")
	body, err = os.ReadFile(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	var receipt map[string]json.RawMessage
	if err := json.Unmarshal(body, &receipt); err != nil {
		t.Fatal(err)
	}
	receipt["binary_sha256"] = json.RawMessage(`"` + strings.Repeat("0", 64) + `"`)
	body, err = json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(receiptPath, body, 0600); err != nil {
		t.Fatal(err)
	}
	run(binary, "install")
	// On Windows uninstall from the original copy so the installed EXE is not in use.
	if output := run(binary, "uninstall"); !strings.Contains(output, "MECA removed.") {
		t.Fatal("wrong uninstallation identity:", output)
	}
	for _, path := range []string{installed, filepath.Join(home, ".meca")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("uninstall left %s: %v", path, err)
		}
	}
	if body, err := os.ReadFile(profile); err != nil || string(body) != original {
		t.Fatalf("uninstall changed the user's shell settings: %q %v", body, err)
	}
}

func TestInstallWithBrowserKeepsBaseOnExtensionFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("browser tools require a non-root user")
	}
	binary := testExecutable(t)
	installHome := t.TempDir()
	ctx := t.Context()
	run := func(program string, args ...string) ([]byte, error) {
		command := exec.CommandContext(ctx, program, args...)
		command.Env = cliEnvironment(installHome,
			"MECA_BROWSER_EXECUTABLE="+filepath.Join(installHome, "missing-browser"))
		return command.CombinedOutput()
	}
	output, err := run(binary, "install", "--ext", "browser")
	if err == nil || !strings.Contains(string(output), "MECA_BROWSER_EXECUTABLE") || !strings.Contains(string(output), "MECA installed at") {
		t.Fatalf("expected completed base installation and browser setup failure: %v\n%s", err, output)
	}
	for _, name := range []string{".meca/config.toml", ".meca/installation.json", ".meca/prompts/single/system.md", ".meca/prompts/team/system.md"} {
		if _, err := os.Stat(filepath.Join(installHome, name)); err != nil {
			t.Fatal(err)
		}
	}
	profile, err := os.ReadFile(filepath.Join(installHome, ".profile"))
	if runtime.GOOS == "windows" {
		if !os.IsNotExist(err) {
			t.Fatal("created a shell profile on Windows", err)
		}
	} else if err != nil || strings.Count(string(profile), "# >>> meca PATH >>>") != 1 {
		t.Fatalf("PATH registration: %q %v", profile, err)
	}
	output, err = run(install.BinaryPath(installHome), "--help")
	if err != nil || !strings.Contains(string(output), "Usage: meca [path]") {
		t.Fatalf("installed command is unusable: %v\n%s", err, output)
	}
}
