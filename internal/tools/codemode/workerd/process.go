// Purpose: Own one network-denied V8 process and its private listener.
// Pattern: Private request-scoped transport with no inherited provider environment.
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
	"github.com/keonho-kim/meca/internal/filemeta"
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
   %s limits=(memoryMb=%d))),
  (name="internet",network=(allow=[]))
 ],
 sockets=[(name="meca",http=(),service="script")]
);
`

type Process struct {
	cmd     *exec.Cmd
	dir     string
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
	_ = os.RemoveAll(p.dir)
}

func Start(ctx context.Context, bridge, code string, heap int) (*Process, error) {
	path, err := binary.ResolveUser(ctx)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(tempBase, "meca-w-")
	if err != nil {
		return nil, err
	}
	owned := false
	defer func() {
		if !owned {
			_ = os.RemoveAll(dir)
		}
	}()
	if err = filemeta.Protect(dir, true); err != nil {
		return nil, err
	}
	token, bindings := capability()
	for name, text := range map[string]string{"runtime.capnp": fmt.Sprintf(config, bindings, heap>>20), "bridge.js": bridge, "task.js": code + ";\nexport default __meca;\n"} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			return nil, err
		}
	}
	cmd, peer, err := launch(ctx, path, dir)
	if err != nil {
		return nil, err
	}
	owned = true
	p := &Process{cmd: cmd, dir: dir, release: processmemory.Track(cmd.Process)}
	var headers http.Header
	if token != "" {
		headers = http.Header{"X-Meca-Channel": {token}}
	}
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	transport := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return peer, nil }}
	p.Conn, _, err = websocket.Dial(dialCtx, "ws://meca/", &websocket.DialOptions{HTTPHeader: headers, HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		peer.Close()
		p.Close()
		return nil, err
	}
	processmemory.ObserveWorker(cmd.Process)
	return p, nil
}
