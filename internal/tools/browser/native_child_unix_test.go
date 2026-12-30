//go:build darwin || linux

// Purpose: Identify only the browser spawned by this native test session.
// Pattern: POSIX process table adapter for the controlled exit scenario.
// Usage: TestNativeBrowserLifetime supplies the fixture daemon PID.
// Related: internal/tools/browser/native_lifetime_test.go.
package browser

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func closeTestChrome(t *testing.T, parent int) {
	t.Helper()
	output, err := exec.CommandContext(t.Context(), "ps", "-A", "-o", "pid=,ppid=,comm=").Output()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range strings.Split(string(output), "\n") {
		fields := strings.Fields(row)
		if len(fields) < 3 || fields[1] != strconv.Itoa(parent) {
			continue
		}
		if !strings.Contains(strings.ToLower(row), "chrom") {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			t.Fatal(err)
		}
		child, err := os.FindProcess(pid)
		if err != nil {
			t.Fatal(err)
		}
		err = child.Kill()
		child.Release()
		if err != nil {
			t.Fatal(err)
		}
		found = true
	}
	if !found {
		t.Fatal("owned Chrome child not found")
	}
}
