//go:build !tui && !windows

// Purpose: Exercise the server's normal termination signal on POSIX systems.
// Pattern: Test process adapter.
// Usage: Request shutdown before joining the executable.
// Related: cmd/meca/server_test.go, cmd/meca/main.go.
package main

import (
	"os/exec"
	"syscall"
)

func serverInterrupt(cmd *exec.Cmd) func() error {
	return func() error { return cmd.Process.Signal(syscall.SIGTERM) }
}
