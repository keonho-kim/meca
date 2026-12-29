// Purpose: Pass anonymous debugging pipes to the Windows browser without a debugging port.
// Pattern: Build-selected platform adapter.
// Usage: Bind only the two child handles and own all Chromium descendants in a job.
// Related: internal/tools/browser/chromium/process.go.
package chromium

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"github.com/keonho-kim/meca/internal/platform"
	"golang.org/x/sys/windows"
)

const tempBase = ""

func launchBrowser(command *exec.Cmd, in, out *os.File) (func() error, error) {
	handles := []syscall.Handle{syscall.Handle(in.Fd()), syscall.Handle(out.Fd())}
	for _, h := range handles {
		if err := windows.SetHandleInformation(windows.Handle(h), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return nil, err
		}
	}
	command.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: handles}
	command.Args = append(command.Args, "--remote-debugging-io-pipes="+strconv.FormatUint(uint64(handles[0]), 10)+","+strconv.FormatUint(uint64(handles[1]), 10))
	return platform.StartJob(command)
}
