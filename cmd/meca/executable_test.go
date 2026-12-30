// Purpose: Exercise the packaged CLI in release CI or build a temporary local test executable.
// Pattern: Package-owned test resource.
// Usage: CLI integration tests call testExecutable before starting isolated subprocesses.
// Related: cmd/meca/headless_test.go, cmd/meca/terminal_test.go, cmd/meca/install_test.go.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/diagnostics"
	"github.com/keonho-kim/meca/internal/distribution"
	"github.com/keonho-kim/meca/internal/nativeruntime"
)

var cliBuild struct {
	once sync.Once
	dir  string
	path string
	err  error
}

func TestMain(m *testing.M) {
	if handled, code := diagnostics.RunStderrRelay(os.Args); handled {
		os.Exit(code)
	}
	// go test sets its own temporary GOCOVERDIR. Preserve child CLI runs
	// for the same opt-in profile as the test process.
	if dir := os.Getenv("MECA_TEST_COVERAGE"); dir != "" {
		if err := os.Setenv("GOCOVERDIR", dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	code := m.Run()
	if cliBuild.dir != "" {
		if err := os.RemoveAll(cliBuild.dir); err != nil {
			fmt.Fprintln(os.Stderr, "remove CLI test executable:", err)
			code = 1
		}
	}
	os.Exit(code)
}

// Never let CLI fixtures resolve a real Windows profile or a live keychain.
func cliEnvironment(home string, extra ...string) []string {
	env := append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "MECA_CREDENTIAL_KEYRING=0", "LC_ALL=C")
	if runtime.GOOS != "windows" {
		env = append(env, "SHELL=/bin/sh")
	}
	return append(env, extra...)
}

func testExecutable(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds and runs the executable")
	}
	if root := os.Getenv("MECA_TEST_RELEASE_DIR"); root != "" && distribution.Name == distribution.Full {
		return filepath.Join(root, "meca")
	}
	cliBuild.once.Do(func() {
		cliBuild.dir, cliBuild.err = os.MkdirTemp("", "meca-cli-test-*")
		if cliBuild.err != nil {
			return
		}
		cliBuild.path = filepath.Join(cliBuild.dir, "meca"+nativeruntime.Suffix)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		tags := "godbus_no_tcp"
		if distribution.Name != distribution.Full {
			tags += "," + string(distribution.Name)
		}
		build := []string{"build", "-tags=" + tags, "-o", cliBuild.path}
		if os.Getenv("MECA_TEST_COVERAGE") != "" {
			build = append(build, "-cover", "-covermode=atomic")
		}
		if out, err := exec.CommandContext(ctx, "go", append(build, ".")...).CombinedOutput(); err != nil {
			cliBuild.err = fmt.Errorf("build CLI fixture: %w\n%s", err, out)
		}
	})
	if cliBuild.err != nil {
		t.Fatal(cliBuild.err)
	}
	return cliBuild.path
}
