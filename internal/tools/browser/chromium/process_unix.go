//go:build darwin || linux

// Purpose: Start isolated Chromium in an owned Unix process group.
// Pattern: Pipe descriptor adapter.
// Usage: The renderer supplies two anonymous child pipe ends.
// Related: internal/tools/browser/chromium/process.go.
package chromium

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

const tempBase = "/tmp"

func launchBrowser(command *exec.Cmd, childInput, childOutput *os.File) (func() error, error) {
	command.ExtraFiles = []*os.File{childInput, childOutput}
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error {
		if err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL); errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		} else {
			return err
		}
	}
	return func() error { return nil }, command.Start()
}
