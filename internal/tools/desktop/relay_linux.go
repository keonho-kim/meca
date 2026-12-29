// Purpose: Run native Windows tests from WSL without redirecting Linux desktop automation.
// Pattern: Per-agent bounded, cancellable child pipe. Only the caller-selected EXE is accessible.
// Usage: MECA_DESKTOP=wsl:/mnt/c/.../meca.exe opts into the matching Windows CLI.
// Related: internal/tools/desktop/worker.go, internal/host/wsl/discovery.go.
package desktop

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host/wsl"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

type relay struct {
	mu       sync.Mutex
	runner   string
	redact   func(string) string
	observer surface.Observer
	release  func()
	view     *surface.Source
	cmd      *exec.Cmd
	pipe     io.WriteCloser
	read     io.ReadCloser
	reply    *bufio.Reader
}

func Bind(state, base string, redact func(string) string, o surface.Observer) Client {
	if path, ok := strings.CutPrefix(os.Getenv("MECA_DESKTOP"), "wsl:"); ok {
		if !wsl.Available() || !filepath.IsAbs(path) || !strings.EqualFold(filepath.Base(path), "meca.exe") {
			return nil
		}
		if f, err := os.Stat(path); err != nil || !f.Mode().IsRegular() {
			return nil
		}
		return &relay{runner: path, redact: redact, observer: o}
	}
	if s := New(state, base, redact, o); s != nil {
		return s
	}
	return nil
}

func (b *relay) start(ctx context.Context, r Request) error {
	if r.Action != "launch" || !strings.EqualFold(filepath.Ext(r.Path), ".exe") || !filepath.IsAbs(r.Path) || strings.ContainsAny(filepath.Base(r.Path), `\:`) {
		return fault.Errorf(diag.DesktopPath)
	}
	slots, err := capacity()
	if err != nil {
		return err
	}
	b.release, err = slots.Acquire(ctx, nil, true)
	if err != nil {
		return err
	}
	if r.Recheck != nil {
		path, err := r.Recheck()
		if err != nil || path != r.Path {
			return fault.Errorf(diag.DesktopPath)
		}
	}
	cmd := exec.Command(b.runner, "--desktop-worker", filepath.Base(r.Path))
	// Let WSL translate the mounted working directory. Reject UNC in the
	// worker and avoid passing raw Windows paths through the model.
	cmd.Dir = filepath.Dir(r.Path)
	cmd.Env = inherited("WSL_INTEROP", "WSL_DISTRO_NAME", "PATH", "HOME")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	b.cmd, b.pipe, b.read, b.reply = cmd, stdin, stdout, bufio.NewReader(stdout)
	return nil
}

func (b *relay) exchange(ctx context.Context, r relayRequest) (relayReply, error) {
	var resp relayReply
	if err := json.NewEncoder(b.pipe).Encode(r); err != nil {
		return resp, err
	}
	var body []byte
	for {
		part, err := b.reply.ReadSlice('\n')
		if len(body)+len(part) > 8<<20 {
			return resp, fault.Errorf(diag.DesktopLimit)
		}
		body = append(body, part...)
		if err == nil {
			break
		}
		if err != bufio.ErrBufferFull {
			return resp, err
		}
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return resp, err
	}
	return resp, ctx.Err()
}

func (b *relay) Run(ctx context.Context, r Request) (Result, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if r.Action == "close" {
		return Result{}, b.stop()
	}
	if b.cmd == nil {
		if err := b.start(ctx, r); err != nil {
			if errors.Is(err, surface.Busy) {
				return Result{Busy: true}, nil
			}
			return Result{}, errors.Join(err, b.stop())
		}
	} else if r.Action == "launch" {
		return Result{}, fault.Errorf(diag.DesktopPath)
	}
	input, output := b.pipe, b.read
	stop := context.AfterFunc(ctx, func() { _ = input.Close(); _ = output.Close() })
	resp, err := b.exchange(ctx, relayRequest{Name: surface.Name(ctx), Action: r.Action, Target: r.Target, Direction: r.Direction, Value: r.Value})
	stop()
	if err != nil {
		return Result{}, errors.Join(fault.Errorf(diag.DesktopFailure, r.Action, "worker disconnected"), b.stop())
	}
	if resp.Failure != "" {
		return Result{}, fault.Errorf(diag.DesktopFailure, r.Action, "Windows")
	}
	out := resp.Data
	out.Text = b.redact(out.Text)
	for i, item := range out.Windows {
		out.Windows[i].Title = b.redact(item.Title)
		out.Windows[i].App = b.redact(item.App)
	}
	if b.view == nil && (out.Window != "" || len(out.Windows) == 1) {
		b.view = b.observer.Attach(ctx, "desktop", b.preview)
	}
	return out, nil
}

func (b *relay) preview(ctx context.Context, source *surface.Source) (surface.Frame, error) {
	if !b.mu.TryLock() {
		return surface.Frame{}, nil
	}
	defer b.mu.Unlock()
	if source != b.view {
		return surface.Frame{}, nil
	}
	mem := processmemory.NewPayloadLease()
	if err := mem.Resize(surface.FrameLimit); err != nil {
		return surface.Frame{}, err
	}
	if ctx.Err() != nil {
		mem.Close()
		return surface.Frame{}, ctx.Err()
	}
	resp, err := b.exchange(context.WithoutCancel(ctx), relayRequest{Action: "frame"})
	if err != nil || resp.Bytes < 0 || resp.Bytes > surface.FrameLimit {
		mem.Close()
		return surface.Frame{}, errors.Join(fault.Errorf(diag.SurfaceFrame), b.stop())
	}
	if resp.Failure != "" {
		mem.Close()
		return surface.Frame{}, fault.Errorf(diag.SurfaceFrame)
	}
	if resp.Bytes == 0 {
		mem.Close()
		return surface.Frame{}, nil
	}
	data := make([]byte, resp.Bytes)
	if _, err := io.ReadFull(b.reply, data); err != nil {
		mem.Close()
		return surface.Frame{}, errors.Join(err, b.stop())
	}
	return surface.Frame{PNG: data, Release: mem.Close, X: resp.X, Y: resp.Y, Pointer: resp.Pointer}, nil
}

func (b *relay) Close(context.Context) error { b.mu.Lock(); defer b.mu.Unlock(); return b.stop() }
func (b *relay) stop() error {
	b.view.Detach()
	var err error
	if b.cmd != nil {
		_ = b.pipe.Close()
		cmd := b.cmd
		timer := time.AfterFunc(12*time.Second, func() { _ = cmd.Process.Kill() })
		err = cmd.Wait()
		timer.Stop()
	}
	if b.release != nil {
		b.release()
	}
	b.cmd, b.pipe, b.read, b.reply, b.release, b.view = nil, nil, nil, nil, nil, nil
	return err
}
