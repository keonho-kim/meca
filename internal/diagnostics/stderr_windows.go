// Purpose: Bound Windows diagnostic writes through a disposable relay.
// Pattern: Build-selected platform adapter.
// Usage: The sink can drain or interrupt a redirected standard error without closing the parent handle.
// Related: internal/diagnostics/stderr_relay.go.
package diagnostics

import (
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"golang.org/x/sys/windows"
)

type Stderr struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	in     io.WriteCloser
	done   chan error
	closed bool
}

var emergencyOutput atomic.Pointer[Stderr]

func OpenStderr() (*Stderr, error) {
	w := new(Stderr)
	emergencyOutput.CompareAndSwap(nil, w)
	return w, nil
}

func (w *Stderr) Write(body []byte) (int, error) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return 0, io.ErrClosedPipe
	}
	if w.cmd == nil {
		exe, err := os.Executable()
		if err != nil {
			w.mu.Unlock()
			return 0, err
		}
		cmd := exec.Command(exe, stderrRelayArgument, strconv.Itoa(os.Getpid()))
		// The parent owns console cancellation. Keep its helper alive until
		// the final log records have been drained or the input pipe closes.
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
		cmd.Env = []string{"GOMAXPROCS=1"}
		cmd.Stdout = os.Stderr
		in, err := cmd.StdinPipe()
		if err != nil {
			w.mu.Unlock()
			return 0, err
		}
		if err = cmd.Start(); err != nil {
			in.Close()
			w.mu.Unlock()
			return 0, err
		}
		w.in, w.cmd, w.done = in, cmd, make(chan error, 1)
		go func() { w.done <- cmd.Wait() }()
	}
	in := w.in
	w.mu.Unlock()
	return in.Write(body)
}

func (w *Stderr) Close() error {
	emergencyOutput.CompareAndSwap(w, nil)
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	cmd := w.cmd
	w.mu.Unlock()
	if cmd == nil {
		return nil
	}
	timer := time.AfterFunc(catalog.LogDrainTimeout, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	w.in.Close()
	return <-w.done
}

func emergencyWrite(body []byte) {
	if w := emergencyOutput.Load(); w != nil {
		_, _ = w.Write(body)
	}
}
