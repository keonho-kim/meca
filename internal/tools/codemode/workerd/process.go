// Purpose: Own one network-denied V8 process and its inherited Unix listener.
// Pattern: Private request-scoped transport with no TCP port or ambient environment.
// Usage: Code Mode starts a worker only after TS7 has accepted the complete script.
// Related: internal/tools/codemode/engine.go, internal/tools/codemode/workerd/install.go.
package workerd

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/coder/websocket"
	"github.com/keonho-kim/meca/internal/processmemory"
)

// Override workerd's implicit "internet" service. A separate deny-only
// service still initializes the default TLS client and requires system CAs.
const config = `using Workerd = import "/workerd/workerd.capnp";
const config :Workerd.Config = (
 services = [
  (name="script",worker=(
   compatibilityDate="2026-12-01",
   modules=[
    (name="bridge.js",esModule=embed "bridge.js"),
    (name="task.js",esModule=embed "task.js")
   ],
   limits=(memoryMb=%d))),
  (name="internet",network=(allow=[]))
 ],
 sockets=[(name="meca",http=(),service="script")]
);
`

type Process struct {
	cmd     *exec.Cmd
	release func()
	*websocket.Conn
}

func (p *Process) Close() {
	_ = p.cmd.Process.Kill()
	if p.Conn != nil {
		_ = p.Conn.CloseNow()
	}
	_ = p.cmd.Wait()
	p.release()
}

func Start(ctx context.Context, bridge, code string, heap int) (*Process, error) {
	path, err := resolve(ctx)
	if err != nil {
		return nil, err
	}
	// Keep paths short on macOS even when the user's temporary directory is deep.
	dir, err := os.MkdirTemp("/tmp", "meca-w-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for name, text := range map[string]string{"runtime.capnp": fmt.Sprintf(config, heap>>20), "bridge.js": bridge, "task.js": code + ";\nexport default __meca;\n"} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			return nil, err
		}
	}
	addr := &net.UnixAddr{Name: filepath.Join(dir, "ipc"), Net: "unix"}
	listener, err := net.ListenUnix("unix", addr)
	if err != nil {
		return nil, err
	}
	defer listener.Close()
	fd, err := listener.File()
	if err != nil {
		return nil, err
	}
	defer fd.Close()
	// Connect before passing the listener to the worker and unlink the address.
	// Only this connected client can submit a program or obtain results.
	peer, err := net.DialUnix("unix", nil, addr)
	if err != nil {
		return nil, err
	}
	if err = listener.Close(); err != nil {
		peer.Close()
		return nil, err
	}
	cmd := exec.CommandContext(ctx, path, "serve", "--socket-fd=meca=3", "runtime.capnp")
	cmd.Env = []string{}
	cmd.Dir = dir
	cmd.ExtraFiles = []*os.File{fd}
	if err = cmd.Start(); err != nil {
		peer.Close()
		return nil, err
	}
	fd.Close()
	p := &Process{cmd: cmd, release: processmemory.Track(cmd.Process)}
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	transport := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return peer, nil }}
	p.Conn, _, err = websocket.Dial(dialCtx, "ws://meca/", &websocket.DialOptions{HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		peer.Close()
		p.Close()
		return nil, err
	}
	processmemory.ObserveWorker(cmd.Process)
	return p, nil
}
