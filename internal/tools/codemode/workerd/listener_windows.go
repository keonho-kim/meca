// Purpose: Hand a preconnected Winsock listener to workerd and authenticate the private WebSocket.
// Pattern: Build-selected platform adapter.
// Usage: Only the MECA dialer receives the per-run capability. No endpoint is chosen by probing a free port.
// Related: internal/tools/codemode/workerd/process.go.
package workerd

import (
	"context"
	"crypto/rand"
	"net"
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
)

const tempBase = ""

func capability() (string, string) {
	key := rand.Text()
	return key, `bindings=[(name="channel",text="` + key + `")],`
}

func launch(ctx context.Context, path, dir string) (*exec.Cmd, net.Conn, error) {
	// A fresh socket has no parent I/O completion port attached to it.
	socket, err := windows.WSASocket(windows.AF_INET, windows.SOCK_STREAM, windows.IPPROTO_TCP, nil, 0, windows.WSA_FLAG_OVERLAPPED|windows.WSA_FLAG_NO_HANDLE_INHERIT)
	if err != nil {
		return nil, nil, err
	}
	defer windows.Closesocket(socket)
	if err = windows.Bind(socket, &windows.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		return nil, nil, err
	}
	if err = windows.Listen(socket, 1); err != nil {
		return nil, nil, err
	}
	addr, err := windows.Getsockname(socket)
	if err != nil {
		return nil, nil, err
	}
	peer, err := (&net.Dialer{}).DialContext(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(addr.(*windows.SockaddrInet4).Port)))
	if err != nil {
		return nil, nil, err
	}
	if err = windows.SetHandleInformation(socket, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
		peer.Close()
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, path, "serve", "--socket-fd=meca="+strconv.FormatUint(uint64(socket), 10), "runtime.capnp")
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(socket)}, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = []string{"TEMP=" + dir, "TMP=" + dir}
	cmd.Dir = dir
	if err = cmd.Start(); err != nil {
		peer.Close()
		return nil, nil, err
	}
	return cmd, peer, nil
}
