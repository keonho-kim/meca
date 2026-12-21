//go:build server && !tui

// Purpose: Verify API-only executable help and early mode rejection.
// Pattern: Isolated executable boundary tests.
// Usage: go test -tags=godbus_no_tcp,server ./cmd/meca -run TestServerDistribution.
// Related: cmd/meca/executable_test.go, cmd/meca/install.go, internal/commands/startup/server.go.
package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServerDistributionExecutable(t *testing.T) {
	binary := testExecutable(t)
	home, project := t.TempDir(), t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	run := func(args ...string) (string, error) {
		command := exec.CommandContext(ctx, binary, args...)
		command.Dir = project
		command.Env = append(os.Environ(), "HOME="+home)
		body, err := command.CombinedOutput()
		return string(body), err
	}
	help, err := run("--help")
	if err != nil || !strings.Contains(help, "MECA (server)") || !strings.Contains(help, "--protocol sse|socket|grpc") {
		t.Fatal("server help:", help, err)
	}
	for _, unavailable := range []string{"--print", "--ui", "meca resume", "--export", "--diagnose"} {
		if strings.Contains(help, unavailable) {
			t.Fatal("server advertises unavailable command:", unavailable)
		}
	}
	for _, args := range [][]string{nil, {"resume"}, {"--print", "hello"}, {"--format", "json", "hello"}, {"--export", "--session", "example"}, {"--diagnose"}, {"--server", "--ui"}, {"--server", "--ui=false"}} {
		if output, err := run(args...); err == nil || !strings.Contains(output, "distribution") {
			t.Fatalf("unsupported invocation %v: %s %v", args, output, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".meca")); !os.IsNotExist(err) {
		t.Fatal("unsupported invocation initialized state", err)
	}
}
