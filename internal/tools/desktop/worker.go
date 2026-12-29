// Purpose: Keep optional Windows interop on local child pipes with one project app per worker.
// Pattern: Request/reply adapter over the same session, without a listener or arbitrary CLI arguments.
// Usage: The Linux WSL client invokes a configured Windows MECA executable.
// Related: internal/tools/desktop/relay.go, cmd/meca/main.go.
package desktop

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/platform"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

// Client is the executor-owned GUI lifetime. A nil client hides the tool.
type Client interface {
	Run(context.Context, Request) (Result, error)
	Close(context.Context) error
}
type relayRequest struct {
	Name                             string
	Action, Target, Value, Direction string
}
type relayReply struct {
	Data    Result
	Failure string
	Bytes   int
	X, Y    float64
	Pointer bool
}

// Worker is an internal stdio entry, not a remote desktop endpoint. Even
// when the host opts into attaching, a child may only launch the named EXE.
func Worker(args []string) (bool, int) {
	if runtime.GOOS != "windows" || len(args) < 2 || args[1] != "--desktop-worker" {
		return false, 0
	}
	if len(args) != 3 || !platform.ValidPath(args[2]) || !filepath.IsLocal(args[2]) || filepath.Base(args[2]) != args[2] || !strings.EqualFold(filepath.Ext(args[2]), ".exe") {
		return true, 1
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return true, 1
	}
	path, err := filepath.Abs(args[2])
	if err != nil || strings.HasPrefix(path, `\\`) {
		return true, 1
	}
	info, err := os.Lstat(path)
	if err != nil || !filemeta.Executable(info) {
		return true, 1
	}
	dir, err := os.MkdirTemp("", "meca-view-")
	if err != nil {
		return true, 1
	}
	defer os.RemoveAll(dir)
	observer := surface.Observer{Workspace: "worker", Registry: &surface.Registry{}}
	s := New(filepath.Join(home, statefs.DirectoryName), dir, func(t string) string { return t }, observer)
	if s == nil {
		return true, 1
	}
	s.mode = "win32"
	ctx := surface.WithConversation(context.Background(), "worker")
	err = serveWorker(ctx, s, path, os.Stdin, os.Stdout)
	if closeErr := s.Close(ctx); err != nil || closeErr != nil {
		return true, 1
	}
	return true, 0
}

func serveWorker(ctx context.Context, s *Session, path string, r io.Reader, w io.Writer) error {
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 8<<20)
	sink := json.NewEncoder(w)
	for lines.Scan() {
		var req relayRequest
		if err := json.Unmarshal(lines.Bytes(), &req); err != nil {
			return err
		}
		resp := relayReply{}
		var frame surface.Frame
		var err error
		if req.Action == "frame" && s.view != nil {
			read, cancel := context.WithTimeout(ctx, 3*time.Second)
			frame, err = s.captureView(read, s.view)
			cancel()
			resp.Bytes, resp.X, resp.Y, resp.Pointer = len(frame.PNG), frame.X, frame.Y, frame.Pointer
		} else {
			input := Request{Action: req.Action, Target: req.Target, Value: req.Value, Direction: req.Direction}
			if input.Action == "launch" {
				input.Path = path
			}
			resp.Data, err = s.Run(surface.WithName(ctx, req.Name), input)
		}
		if err != nil {
			resp.Failure = fault.PublicMessage(err, s.redact)
		}
		err = sink.Encode(resp)
		if err == nil && resp.Bytes != 0 {
			_, err = w.Write(frame.PNG)
		}
		if frame.Release != nil {
			frame.Release()
		}
		if err != nil || req.Action == "close" {
			return err
		}
	}
	return lines.Err()
}
