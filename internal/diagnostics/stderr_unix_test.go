//go:build linux || darwin

// Purpose: Keep inherited output flags intact and bound queued writes behind a full pipe.
// Pattern: Unix descriptor ownership regression tests.
// Usage: go test ./internal/diagnostics -run TestStderr.
// Related: internal/diagnostics/stderr_unix.go, internal/diagnostics/writer.go.
package diagnostics

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestStderrKeepsInheritedFlags(t *testing.T) {
	before, err := unix.FcntlInt(2, unix.F_GETFL, 0)
	if err != nil {
		t.Fatal(err)
	}
	output, err := OpenStderr()
	if err != nil {
		t.Fatal(err)
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := unix.FcntlInt(2, unix.F_GETFL, 0)
	if err != nil || before != after {
		t.Fatal("diagnostics changed shared output flags", before, after, err)
	}
}

func fullPipe(t *testing.T, body []byte) ([]int, int) {
	t.Helper()
	fds := make([]int, 2)
	if err := unix.Pipe(fds); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(fds[0]) })
	t.Cleanup(func() { _ = unix.Close(fds[1]) })
	if err := unix.SetNonblock(fds[1], true); err != nil {
		t.Fatal(err)
	}
	buffered := 0
	for {
		n, err := unix.Write(fds[1], body)
		buffered += max(0, n)
		if errors.Is(err, unix.EAGAIN) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return fds, buffered
}

func pipeOutput(t *testing.T, fd int) *Stderr {
	t.Helper()
	if err := unix.SetNonblock(fd, false); err != nil {
		t.Fatal(err)
	}
	output, err := openStderr(fd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = output.Close() })
	return output
}

func TestStderrBoundsFullPipe(t *testing.T) {
	body := make([]byte, 4096)
	fds, _ := fullPipe(t, body)
	output := pipeOutput(t, fds[1])
	for range 512 {
		if _, err := output.Write(body); errors.Is(err, unix.EAGAIN) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("blocked stderr exceeded the bounded relay buffer")
}

func TestPartlyFullStderrPipeRemainsClosable(t *testing.T) {
	body := make([]byte, maxRecordBytes-1)
	fds, buffered := fullPipe(t, body)
	if _, err := unix.Read(fds[0], make([]byte, 1024)); err != nil {
		t.Fatal(err)
	}
	output := pipeOutput(t, fds[1])
	finished := make(chan error, 1)
	go func() { _, err := output.Write(body); finished <- err }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		_, _ = unix.Read(fds[0], make([]byte, buffered))
		<-finished
		t.Fatal("stderr write blocked behind ordinary pipe backpressure")
	}
	go func() { finished <- output.Close() }()
	select {
	case err := <-finished:
		if !errors.Is(err, ErrWrite) {
			t.Fatal("undelivered diagnostics did not report output failure", err)
		}
	case <-ctx.Done():
		_, _ = unix.Read(fds[0], make([]byte, buffered))
		<-finished
		t.Fatal("diagnostic relay was not terminated and joined")
	}
}
