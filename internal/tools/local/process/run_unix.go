//go:build linux || darwin

// Purpose: Run shell commands and clean up their process groups on exit or cancellation.
// Pattern: Process Adapter.
// Usage: Prepared calls supply the project directory, command and prepared environment snapshot.
// Related: internal/tools/local/command.go, internal/tools/local/process/group_darwin.go, internal/tools/local/process/group_linux.go.

package process

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tools/searchbin"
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

// start launches synchronously; its owner joins once, then materializes the capture.
func start(ctx context.Context, input Command, stdout, stderr *cappedOutput) (startedCommand, error) {
	if !filepath.IsAbs(input.Directory) {
		return startedCommand{}, faults.Errorf(diagcatalog.ProcessCommandWorkingDirectoryMustBeAbsolute)
	}
	command := exec.CommandContext(ctx, "/bin/sh", "-c", input.Text)
	command.Dir = input.Directory
	command.Env = input.Env
	if input.Stdin != "" {
		command.Stdin = strings.NewReader(input.Stdin)
	}
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error {
		return stopGroup(command.Process.Pid)
	}
	command.WaitDelay = 2 * time.Second
	command.Stdout, command.Stderr = stdout, stderr
	if err := command.Start(); err != nil {
		return startedCommand{}, err
	}
	var untrack func()
	if input.Search {
		untrack = processmemory.TrackSearch(command.Process, searchbin.IsSearch)
	}
	var executionCause error
	wait := func() error {
		runErr := command.Wait()
		if untrack != nil {
			untrack()
		}
		if ctx.Err() != nil {
			executionCause = context.Cause(ctx)
		}
		// The shell may have left background processes in its group.
		if err := stopGroup(command.Process.Pid); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return errors.Join(runErr, err)
		}
		return runErr
	}
	viewBytes := input.ViewBytes
	output := func(runErr error) (Output, error) {
		outCapture, errCapture := stdout.snapshot(0), stderr.snapshot(0)
		output := Output{ViewBytes: viewBytes, Revisions: [2]uint64{outCapture.Revision, errCapture.Revision}, Started: true, Stdout: outCapture.Text, Stderr: errCapture.Text, ExitCode: -1, Truncated: stdout.isTruncated() || stderr.isTruncated(), Status: diagcatalog.ExecutionFailed}
		if err := errors.Join(stdout.captureError(), stderr.captureError()); err != nil {
			return output, errors.Join(runErr, err)
		}
		if executionCause != nil {
			cause := executionCause
			output.Status = diagcatalog.Interrupted
			if errors.Is(executionCause, context.DeadlineExceeded) {
				output.Status = diagcatalog.Timeout
				cause = context.DeadlineExceeded
			}
			return output, cause
		}
		if runErr != nil {
			// A joined cleanup failure must not be hidden by a nonzero shell exit.
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok {
				return output, runErr
			}
			output.ExitCode = exitErr.ExitCode()
		} else {
			output.ExitCode = 0
		}
		output.Status = "exited"
		return output, nil
	}
	return startedCommand{wait: wait, output: output}, nil
}
