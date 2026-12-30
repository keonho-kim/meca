//go:build !windows

// Purpose: Verify a downloaded distribution installs and starts.
// Pattern: Executable integration test with a local HTTPS release.
// Usage: go test ./internal/commands/upgrade -run TestUpgradeDistributionAcceptance.
// Related: internal/commands/upgrade/upgrade.go, internal/commands/install/install.go, internal/commands/upgrade/reinstall_test.go.
package upgrade

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/commands/install"
)

func TestUpgradeDistributionAcceptance(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the release installer")
	}
	ctx := t.Context()
	var archive []byte
	if root := os.Getenv("MECA_TEST_RELEASE_DIR"); root != "" {
		// Exercise the exact tarball, including its notices and executable.
		var err error
		archive, err = os.ReadFile(filepath.Join(root, "release.tar.gz"))
		if err != nil {
			t.Fatal(err)
		}
	} else {
		binary := filepath.Join(t.TempDir(), "meca")
		build := exec.CommandContext(ctx, "go", "build", "-tags=godbus_no_tcp", "-o", binary, "../../../cmd/meca")
		if output, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, output)
		}
		body, err := os.ReadFile(binary)
		if err != nil {
			t.Fatal(err)
		}
		archive = tarball(t, archiveEntry{name: "meca", content: string(body)})
	}
	home := t.TempDir()
	previous := filepath.Join(t.TempDir(), "previous")
	if err := os.WriteFile(previous, []byte("previous installed binary"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := install.Install(ctx, install.Options{Home: home, Executable: previous, Shell: "/bin/sh", Path: "/usr/bin:/bin"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", "/bin/sh")
	client := releaseFixture(t, archive, nil, nil)
	if result, err := Run(ctx, home, client); err != nil || result.AlreadyCurrent {
		t.Fatalf("release replacement: %+v %v", result, err)
	}
	command := exec.CommandContext(ctx, install.BinaryPath(home), "--help")
	command.Env = append(os.Environ(), "HOME="+home)
	if output, err := command.CombinedOutput(); err != nil || !strings.Contains(string(output), "--ui") || !strings.Contains(string(output), "--print") {
		t.Fatalf("installed executable: %v\n%s", err, output)
	}
	assertNoStaging(t, home)
}
