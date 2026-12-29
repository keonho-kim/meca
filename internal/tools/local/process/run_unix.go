//go:build linux || darwin

// Purpose: Run shell commands and clean up their process groups on exit or cancellation.
// Pattern: Process Adapter.
// Usage: Prepared calls supply the project directory, command and prepared environment snapshot.
// Related: internal/tools/local/command.go, internal/tools/local/process/group_darwin.go, internal/tools/local/process/group_linux.go.

package process

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

func stopGroup(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if err == nil {
		return nil
	}
	if groupGone(pid, err) {
		return os.ErrProcessDone
	}
	return os.NewSyscallError("kill process group", err)
}

func ShellCommand(ctx context.Context, text string) (*exec.Cmd, func(), error) {
	return exec.CommandContext(ctx, "/bin/sh", "-c", text), func() {}, nil
}
func launch(command *exec.Cmd) (func() error, error) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	finish := func() error { return stopGroup(command.Process.Pid) }
	command.Cancel = finish
	return finish, command.Start()
}
