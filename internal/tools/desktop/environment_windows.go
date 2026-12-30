// Purpose: Own the Windows app tree and optionally bind both it and UIA to a Win32 desktop.
// Pattern: Explicit desktop identity, job-scoped processes and allowlisted stdio handles.
// Usage: Each launched app gets a private desktop unless the current login is explicitly selected.
// Related: internal/platform/job_windows.go, internal/tools/desktop/windows.go.
package desktop

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"unicode/utf16"
	"unsafe"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/platform"
	"golang.org/x/sys/windows"
)

func (e *environment) prepare(ctx context.Context) error {
	if e.mode != "win32" {
		return fault.Errorf(diag.DesktopUnsupported)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	user32 := windows.NewLazySystemDLL("user32.dll")
	create := user32.NewProc("CreateDesktopW")
	closeDesktop := user32.NewProc("CloseDesktop")
	name := "MECA-" + rand.Text()
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	// Never switch the user's input desktop. A disposable locked thread
	// prevents any attachment from following a Go worker into another task.
	result := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		h, _, cause := create.Call(uintptr(unsafe.Pointer(ptr)), 0, 0, 0, 0x0001|0x0002|0x0040|0x0080, 0)
		runtime.KeepAlive(ptr)
		if h == 0 {
			result <- cause
			return
		}
		e.desktopName = "WinSta0\\" + name
		e.cleanup = append(e.cleanup, func() error {
			if ok, _, err := closeDesktop.Call(h); ok == 0 {
				return err
			}
			return nil
		})
		result <- nil
	}()
	return <-result
}

func (e *environment) start(cmd *exec.Cmd) error {
	if e.desktopName != "" {
		p, err := e.spawn(cmd, nil)
		if err != nil {
			return err
		}
		e.pid = int(p.pid)
		e.cleanup = append(e.cleanup, p.close)
		return nil
	}
	closeJob, err := platform.StartJob(cmd)
	if err != nil {
		return err
	}
	e.cleanup = append(e.cleanup, func() error {
		err := closeJob()
		_ = cmd.Wait()
		return err
	})
	return nil
}

type child struct {
	job, process windows.Handle
	pid          uint32
}

func (p child) close() error {
	err := windows.CloseHandle(p.job)
	_, wait := windows.WaitForSingleObject(p.process, windows.INFINITE)
	return errors.Join(err, wait, windows.CloseHandle(p.process))
}

// PROC_THREAD_ATTRIBUTE_JOB_LIST is ProcThreadAttributeValue(13,FALSE,TRUE,FALSE)
// in WinBase.h. x/sys exposes the handle list but not the job list.
const jobList = 0x0002000d

// Explicit lpDesktop and job assignment at creation keep the child on its
// requested desktop and avoid a start-to-assignment orphan window.
func (e *environment) spawn(cmd *exec.Cmd, files []*os.File) (child, error) {
	app, err := windows.UTF16PtrFromString(cmd.Path)
	if err != nil {
		return child{}, err
	}
	args, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(cmd.Args))
	if err != nil {
		return child{}, err
	}
	dir, err := windows.UTF16PtrFromString(cmd.Dir)
	if err != nil {
		return child{}, err
	}
	var start windows.StartupInfoEx
	start.Desktop, err = windows.UTF16PtrFromString(e.desktopName)
	if err != nil {
		return child{}, err
	}
	start.Cb = uint32(unsafe.Sizeof(start))
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_NO_WINDOW | windows.CREATE_UNICODE_ENVIRONMENT)
	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return child{}, err
	}
	defer attrs.Delete()
	start.ProcThreadAttributeList = attrs.List()
	if len(files) > 0 {
		var handles [3]windows.Handle
		for i, f := range files {
			err := windows.DuplicateHandle(windows.CurrentProcess(), windows.Handle(f.Fd()), windows.CurrentProcess(), &handles[i], 0, true, windows.DUPLICATE_SAME_ACCESS)
			if err != nil {
				return child{}, err
			}
			defer windows.CloseHandle(handles[i])
		}
		if err = attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), unsafe.Sizeof(handles)); err != nil {
			return child{}, err
		}
		start.Flags = windows.STARTF_USESTDHANDLES
		start.StdInput, start.StdOutput, start.StdErr = handles[0], handles[1], handles[2]
	}
	job, err := platform.NewProcessJob()
	if err != nil {
		return child{}, err
	}
	if err = attrs.Update(jobList, unsafe.Pointer(&job), unsafe.Sizeof(job)); err != nil {
		return child{}, errors.Join(err, windows.CloseHandle(job))
	}
	env := slices.Clone(cmd.Env)
	// platform.Inherit uses fixed key casing, so sorting only keys never copies
	// user paths or folds environment values.
	slices.SortFunc(env, func(a, b string) int {
		k, _, _ := strings.Cut(a, "=")
		l, _, _ := strings.Cut(b, "=")
		return strings.Compare(strings.ToUpper(k), strings.ToUpper(l))
	})
	block := utf16.Encode([]rune(strings.Join(env, "\x00") + "\x00\x00"))
	var p windows.ProcessInformation
	if err = windows.CreateProcess(app, args, nil, nil, len(files) > 0, flags, &block[0], dir, &start.StartupInfo, &p); err != nil {
		return child{}, errors.Join(err, windows.CloseHandle(job))
	}
	_ = windows.CloseHandle(p.Thread)
	return child{job, p.Process, p.ProcessId}, nil
}

func (e *environment) run(ctx context.Context, cmd *exec.Cmd) error {
	if e.desktopName == "" {
		return cmd.Run()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	discard, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer discard.Close()
	// Most calls have no input. Only fill needs a writer and a second pipe.
	input := discard
	var writer *os.File
	if cmd.Stdin != nil {
		input, writer, err = os.Pipe()
		if err != nil {
			return err
		}
		defer writer.Close()
		defer input.Close()
	}
	output, sender, err := os.Pipe()
	if err != nil {
		return err
	}
	defer output.Close()
	p, err := e.spawn(cmd, []*os.File{input, sender, discard})
	_ = sender.Close()
	if err != nil {
		return err
	}
	defer p.close()
	if writer != nil {
		_ = input.Close()
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = windows.TerminateJobObject(p.job, 1); close(done) })
	defer func() {
		if !stop() {
			<-done
		}
	}()
	var sent chan error
	if writer != nil {
		sent = make(chan error, 1)
		go func() {
			_, err := io.Copy(writer, cmd.Stdin)
			_ = writer.Close()
			sent <- err
		}()
	}
	_, err = io.Copy(cmd.Stdout, output)
	if err != nil {
		_ = windows.TerminateJobObject(p.job, 1)
	}
	if _, wait := windows.WaitForSingleObject(p.process, windows.INFINITE); wait != nil {
		return wait
	}
	var code uint32
	if status := windows.GetExitCodeProcess(p.process, &code); status != nil {
		return status
	}
	if sent != nil {
		err = errors.Join(err, <-sent)
	}
	if code != 0 && err == nil {
		return fault.Errorf(diag.DesktopFailure, "helper", "nonzero exit")
	}
	return err
}
