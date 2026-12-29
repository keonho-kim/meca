// Purpose: Start each owned Windows process tree inside its own kill-on-close job.
// Pattern: Build-selected platform adapter.
// Usage: Start suspended, bind the job, resume only the primary thread and release after Wait.
// Related: internal/tools/local/process/run_windows.go.
package platform

import (
	"errors"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Go closes the primary thread handle inside Cmd.Start. Resume only the
// suspended process we just assigned, without scanning other processes.
var resumeProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")

func StartJob(cmd *exec.Cmd) (func() error, error) {
	if err := resumeProcess.Find(); err != nil {
		return nil, err
	}
	job, err := NewProcessJob()
	if err != nil {
		return nil, err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = new(syscall.SysProcAttr)
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED | windows.CREATE_NO_WINDOW
	// os/exec can cancel immediately after Start. Wait for assignment before
	// terminating the job. The job owns the root too, so a second Process.Kill
	// can race process teardown and report a spurious access-denied error.
	ready := make(chan struct{})
	if cmd.Cancel != nil {
		cmd.Cancel = sync.OnceValue(func() error {
			<-ready
			return windows.TerminateJobObject(job, 1)
		})
	}
	if err = cmd.Start(); err != nil {
		return nil, errors.Join(err, windows.CloseHandle(job))
	}
	err = joinAndResume(job, uint32(cmd.Process.Pid))
	close(ready)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, errors.Join(err, windows.CloseHandle(job))
	}
	return func() error { return windows.CloseHandle(job) }, nil
}

func joinAndResume(job windows.Handle, pid uint32) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	if err = windows.AssignProcessToJobObject(job, process); err != nil {
		return err
	}
	status, _, _ := resumeProcess.Call(uintptr(process))
	if int32(status) < 0 {
		return windows.NTStatus(status).Errno()
	}
	return nil
}

// NewProcessJob owns only explicitly assigned children. Closing the last
// handle stops their descendants, including a partially launched UI helper.
func NewProcessJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil {
		return 0, errors.Join(err, windows.CloseHandle(job))
	}
	return job, nil
}
