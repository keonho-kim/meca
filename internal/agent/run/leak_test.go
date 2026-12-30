// Purpose: Isolate bundled tools and check that the runtime joins all workers.
// Pattern: Package lifecycle test boundary.
// Usage: go test ./internal/agent/run.
// Related: internal/agent/run/batch_wave.go, internal/agent/run/usage.go.
package run

import (
	"fmt"
	"os"
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	// Share only digest-verified executables. Projects, credentials and
	// journals still have independent lifetimes.
	home, err := os.MkdirTemp("", "meca-run-tests-*")
	if err != nil {
		panic(err)
	}
	exit := func(code int) {
		if err := os.RemoveAll(home); err != nil {
			fmt.Fprintln(os.Stderr, err)
			code = 1
		}
		os.Exit(code)
	}
	for _, name := range []string{"HOME", "USERPROFILE"} {
		if err := os.Setenv(name, home); err != nil {
			fmt.Fprintln(os.Stderr, err)
			exit(1)
		}
	}
	goleak.VerifyTestMain(m, goleak.Cleanup(exit))
}
