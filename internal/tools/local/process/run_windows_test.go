// Purpose: Exercise native PowerShell text, retained stdin and exit status.
// Pattern: Build-selected platform adapter.
// Usage: Run with the Windows inbox PowerShell or pwsh installed.
// Related: internal/tools/local/process/run_windows.go.
package process

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWindowsShell(t *testing.T) {
	t.Run("preferred", checkWindowsShell)
	t.Run("inbox", func(t *testing.T) {
		t.Setenv("PATH", filepath.Join(os.Getenv("SystemRoot"), "System32"))
		checkWindowsShell(t)
	})
}
func checkWindowsShell(t *testing.T) {
	project := filepath.Join(t.TempDir(), "한글 project")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	out, err := Run(t.Context(), project, "[Console]::Write((Get-Location).Path)", os.Environ())
	want, expectedErr := os.Stat(project)
	got, actualErr := os.Stat(strings.TrimSpace(out.Stdout))
	if err != nil || out.ExitCode != 0 || expectedErr != nil || actualErr != nil || !os.SameFile(want, got) {
		t.Fatalf("project=%q exit=%d err=%v", out.Stdout, out.ExitCode, err)
	}
	for _, padding := range []int{0, 40000} {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd, cleanup, err := ShellCommand(ctx, "#"+strings.Repeat("x", padding)+"\n[Console]::Write('작업 '+[Console]::In.ReadLine()); cmd.exe /d /c exit 17")
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		cmd.Dir = t.TempDir()
		cmd.Env = os.Environ()
		cmd.Stdin = strings.NewReader("입력\n")
		var output strings.Builder
		cmd.Stdout = &output
		done, err := launch(cmd)
		if err != nil {
			t.Fatal(err)
		}
		err = cmd.Wait()
		var exit *exec.ExitError
		if e := done(); e != nil {
			t.Fatal(e)
		}
		if !errors.As(err, &exit) || exit.ExitCode() != 17 || output.String() != "작업 입력" {
			t.Fatalf("got %q, %v", output.String(), err)
		}
	}
}
