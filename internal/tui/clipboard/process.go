// Purpose: Receive one size-prefixed clipboard snapshot and join its owned subprocess on every exit.
// Pattern: Bounded binary IPC adapter.
// Usage: macOS reader workers and WSL PowerShell use the same frame contract.
// Related: internal/tui/clipboard/worker.go, internal/tui/clipboard/wsl.go, internal/processmemory/lease.go.
package clipboard

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/keonho-kim/meca/internal/agent/media"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
)

func readProcess(ctx context.Context, cmd *exec.Cmd) (imageSnapshot, error) {
	cmd.WaitDelay = time.Second
	// WSL forwards an interrupt through its interop channel. An immediate
	// SIGKILL can destroy only the proxy and strand the Windows process.
	if runtime.GOOS != "windows" {
		cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return imageSnapshot{}, err
	}
	defer pipe.Close()
	if err = cmd.Start(); err != nil {
		return imageSnapshot{}, err
	}
	// WSL's host process can outlive its Linux proxy and retain stdout. Closing
	// our read end on cancellation makes frame reads independent of that proxy.
	stop := context.AfterFunc(ctx, func() { _ = pipe.Close() })
	defer stop()
	memory := processmemory.NewPayloadLease()
	defer memory.Close()
	value, readErr := readFrame(pipe, memory.Resize)
	var abort *time.Timer
	var aborted chan struct{}
	if readErr != nil && ctx.Err() == nil {
		_ = cmd.Cancel()
		aborted = make(chan struct{})
		abort = time.AfterFunc(cmd.WaitDelay, func() {
			_ = cmd.Process.Kill()
			close(aborted)
		})
	}
	waitErr := cmd.Wait()
	if abort != nil && !abort.Stop() {
		<-aborted
	}
	if ctx.Err() != nil {
		return imageSnapshot{}, ctx.Err()
	}
	var failure *faults.Error
	if errors.As(readErr, &failure) {
		return imageSnapshot{}, readErr
	}
	if errors.Is(readErr, errImageLimit) || errors.Is(readErr, errNoData) {
		return imageSnapshot{}, readErr
	}
	if waitErr != nil {
		return imageSnapshot{}, waitErr
	}
	return value, readErr
}

func readFrame(r io.Reader, reserve func(int) error) (imageSnapshot, error) {
	var header [9]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return imageSnapshot{}, err
	}
	n := binary.BigEndian.Uint64(header[1:])
	if header[0] == workerEmpty && n == 0 {
		return imageSnapshot{}, errNoData
	}
	if header[0] == workerLimit && n == 0 {
		return imageSnapshot{}, errImageLimit
	}
	limit := uint64(media.MaxBytes)
	if header[0] == 1 {
		limit = 8192
	} else if header[0] != 0 {
		return imageSnapshot{}, errUnsupported
	}
	if n == 0 {
		return imageSnapshot{}, errNoData
	}
	if n > limit {
		return imageSnapshot{}, errImageLimit
	}
	if reserve != nil {
		if err := reserve(int(n)); err != nil {
			return imageSnapshot{}, err
		}
	}
	data := make([]byte, int(n))
	if _, err := io.ReadFull(r, data); err != nil {
		return imageSnapshot{}, err
	}
	var extra [1]byte
	if n, err := r.Read(extra[:]); n != 0 || !errors.Is(err, io.EOF) {
		return imageSnapshot{}, errUnsupported
	}
	if header[0] == 1 {
		return imageSnapshot{FileURL: string(data)}, nil
	}
	return imageSnapshot{Data: data}, nil
}
