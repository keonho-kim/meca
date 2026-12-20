// Purpose: Verify the built MECA command installs, recovers its receipt and cleanly removes its own state.
// Pattern: Temporary-home executable integration checks.
// Usage: go test ./cmd/meca -run TestInstallExecutable.
// Related: cmd/meca/executable_test.go, cmd/meca/install.go, internal/commands/install/binary.go.
package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

func TestInstallReturnsToTerminal(t *testing.T) {
	home := t.TempDir()
	shell := filepath.Join(home, "sh")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\nexit 42\n"), 0700); err != nil {
		t.Fatal(err)
	}
	master, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer terminal.Close()
	cmd := exec.CommandContext(t.Context(), testExecutable(t), "install")
	cmd.Env = append(os.Environ(), "HOME="+home, "SHELL="+shell, "PATH=/usr/bin:/bin")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
	if err := cmd.Run(); err != nil {
		t.Fatalf("terminal install (exit 42 indicates shell execution): %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".profile")); err != nil {
		t.Fatal(err)
	}
}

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
		command.Env = append(os.Environ(), "HOME="+home, "SHELL=/bin/sh", "PATH=/usr/bin:/bin")
		body, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s %v", args, body, err)
		}
		return string(body)
	}
	if output := run(binary, "install"); !strings.Contains(output, "MECA 설치 완료:") {
		t.Fatal("wrong installation identity:", output)
	}
	installed := filepath.Join(home, ".local/bin/meca")
	if output := run(installed, "--help"); !strings.Contains(output, "Usage: meca [path]") {
		t.Fatal("installed command did not run:", output)
	}
	body, err := os.ReadFile(profile)
	if err != nil || strings.Count(string(body), "# >>> meca PATH >>>") != 1 {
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
	if output := run(installed, "uninstall"); !strings.Contains(output, "MECA 삭제 완료:") {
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
		command.Env = append(os.Environ(),
			"HOME="+installHome, "SHELL=/bin/sh", "PATH=/usr/bin:/bin",
			"MECA_BROWSER_EXECUTABLE="+filepath.Join(installHome, "missing-browser"))
		return command.CombinedOutput()
	}
	output, err := run(binary, "install", "--ext", "browser")
	if err == nil || !strings.Contains(string(output), "MECA_BROWSER_EXECUTABLE") || !strings.Contains(string(output), "MECA 설치 완료:") {
		t.Fatalf("expected completed base installation and browser setup failure: %v\n%s", err, output)
	}
	for _, name := range []string{".meca/config.toml", ".meca/installation.json", ".meca/prompts/single/system.md", ".meca/prompts/team/system.md"} {
		if _, err := os.Stat(filepath.Join(installHome, name)); err != nil {
			t.Fatal(err)
		}
	}
	profile, err := os.ReadFile(filepath.Join(installHome, ".profile"))
	if err != nil || strings.Count(string(profile), "# >>> meca PATH >>>") != 1 {
		t.Fatalf("PATH registration: %q %v", profile, err)
	}
	output, err = run(filepath.Join(installHome, ".local/bin/meca"), "--help")
	if err != nil || !strings.Contains(string(output), "Usage: meca [path]") {
		t.Fatalf("installed command is unusable: %v\n%s", err, output)
	}
}
