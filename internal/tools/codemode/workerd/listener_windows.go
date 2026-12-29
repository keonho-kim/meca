// Purpose: Let workerd bind a private loopback endpoint and report readiness through stdout.
// Pattern: One-use capability with native workerd control events.
// Usage: Only the bound socket's port is accepted, never a probed or externally supplied address.
// Related: internal/tools/codemode/workerd/process.go.
package workerd

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const tempBase = ""

func capability() (string, string) {
	key := rand.Text()
	return key, `bindings=[(name="channel",text="` + key + `")],`
}

func launch(ctx context.Context, path, dir string) (*exec.Cmd, net.Conn, error) {
	cmd := exec.CommandContext(ctx, path, "serve", "--socket-addr=meca=127.0.0.1:0", "--control-fd=1", "runtime.capnp")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Dir = dir
	cmd.Env = []string{"TEMP=" + dir, "TMP=" + dir, "USERPROFILE=" + dir, "LOCALAPPDATA=" + dir, "APPDATA=" + dir}
	control, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	defer control.Close()
	if err = cmd.Start(); err != nil {
		return nil, nil, err
	}
	ready, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	stop := context.AfterFunc(ready, func() { _ = cmd.Process.Kill() })
	defer stop()
	var event struct {
		Event, Socket string
		Port          uint16
	}
	err = json.NewDecoder(io.LimitReader(control, 4096)).Decode(&event)
	if err == nil && (event.Event != "listen" || event.Socket != "meca" || event.Port == 0) {
		err = os.ErrInvalid
	}
	if err == nil {
		peer, connectErr := (&net.Dialer{}).DialContext(ready, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(event.Port))))
		if connectErr == nil {
			return cmd, peer, nil
		}
		err = connectErr
	}
	_ = cmd.Process.Kill()
	return nil, nil, errors.Join(ready.Err(), err, cmd.Wait())
}
