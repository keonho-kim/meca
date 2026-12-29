// Purpose: Check real child startup, exit reporting and cancellation under an owned Windows job.
// Pattern: Build-selected platform adapter.
// Usage: Run on Windows without external scripts or a network connection.
// Related: internal/platform/job_windows.go.
package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestWindowsOwnedProcess(t *testing.T) {
	switch os.Getenv("MECA_JOB_TEST") {
	case "wait":
		time.Sleep(time.Minute)
		return
	case "child":
		os.Exit(17)
	}
	for _, interrupt := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestWindowsOwnedProcess$")
		cmd.Env = append(os.Environ(), "MECA_JOB_TEST=child")
		if interrupt {
			cmd.Env = append(os.Environ(), "MECA_JOB_TEST=wait")
		}
		closeJob, err := StartJob(cmd)
		if err != nil {
			t.Fatal(err)
		}
		if interrupt {
			cancel()
		}
		err = cmd.Wait()
		if e := closeJob(); e != nil {
			t.Fatal(e)
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) || !interrupt && exit.ExitCode() != 17 || interrupt && exit.ExitCode() == 0 {
			t.Fatal(err)
		}
	}
}
