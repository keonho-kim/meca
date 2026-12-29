//go:build linux || darwin

// Purpose: Pass a private preconnected Unix listener to workerd.
// Pattern: Build-selected platform adapter.
// Usage: Start unlinks the address before spawning the worker.
// Related: internal/tools/codemode/workerd/process.go.
package workerd

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
)

const tempBase = "/tmp"

func capability() (string, string) { return "", "" }
func launch(ctx context.Context, path, dir string) (*exec.Cmd, net.Conn, error) {
	addr := &net.UnixAddr{Name: filepath.Join(dir, "ipc"), Net: "unix"}
	listener, err := net.ListenUnix("unix", addr)
	if err != nil {
		return nil, nil, err
	}
	defer listener.Close()
	fd, err := listener.File()
	if err != nil {
		return nil, nil, err
	}
	defer fd.Close()
	// Connect before passing the listener to the worker and unlink the address.
	// Only this connected client can submit a program or obtain results.
	peer, err := net.DialUnix("unix", nil, addr)
	if err != nil {
		return nil, nil, err
	}
	if err = listener.Close(); err != nil {
		peer.Close()
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, path, "serve", "--socket-fd=meca=3", "runtime.capnp")
	cmd.Env = []string{}
	cmd.Dir = dir
	cmd.ExtraFiles = []*os.File{fd}
	if err = cmd.Start(); err != nil {
		peer.Close()
		return nil, nil, err
	}
	fd.Close()
	return cmd, peer, nil
}
