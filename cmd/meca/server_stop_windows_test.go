//go:build !tui

// Purpose: Send a console interrupt to the test server without signalling the runner.
// Pattern: Test process group scoped to one executable.
// Usage: Prepare before starting the server and call the returned function at shutdown.
// Related: cmd/meca/server_test.go, cmd/meca/main.go.
package main

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func serverInterrupt(cmd *exec.Cmd) func() error {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	return func() error {
		return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(cmd.Process.Pid))
	}
}
