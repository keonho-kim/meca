//go:build linux || darwin

// Purpose: Keep temporary app and display processes in private Unix process groups.
// Pattern: Short-lived process supervision without system-wide process searches.
// Usage: The environment reaps each owned leader on release.
// Related: internal/tools/desktop/environment.go.
package desktop

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
)

func (*environment) run(_ context.Context, cmd *exec.Cmd) error { return cmd.Run() }

func (e *environment) start(c *exec.Cmd) error {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := c.Start(); err != nil {
		return err
	}
	e.cleanup = append(e.cleanup, func() error {
		// The unreaped leader pins this pid until the final group signal.
		err := syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		_ = c.Wait()
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return err
	})
	return nil
}
