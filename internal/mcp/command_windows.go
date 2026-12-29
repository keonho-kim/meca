// Purpose: Contain each native stdio MCP server and its descendants in one owned Windows job.
// Pattern: Build-selected platform adapter.
// Usage: The SDK frames messages and closes stdin before the process tree is joined.
// Related: internal/mcp/client.go.
package mcp

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/platform"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type windowsCommand struct{ cmd *exec.Cmd }

func commandTransport(cmd *exec.Cmd) sdk.Transport {
	for _, key := range []string{"USERPROFILE", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP", "PATHEXT", "SystemRoot", "ComSpec", "ProgramFiles"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	return windowsCommand{cmd}
}

type jobInput struct {
	io.Writer
	close func() error
}

func (w jobInput) Close() error { return w.close() }

func (t windowsCommand) Connect(ctx context.Context) (sdk.Connection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cmd := t.cmd
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, errors.Join(err, out.Close())
	}
	finish, err := platform.StartJob(cmd)
	if err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	release := sync.OnceValue(finish)
	closeInput := sync.OnceValue(func() error {
		// Allow the same shutdown grace as the SDK. Closing the job also
		// interrupts a blocked pipe if a descendant kept its handles open.
		timer := time.AfterFunc(time.Second, func() { _ = release() })
		defer timer.Stop()
		err := in.Close()
		_ = cmd.Wait()
		return errors.Join(err, release())
	})
	transport := sdk.IOTransport{Reader: io.NopCloser(out), Writer: jobInput{in, closeInput}, MaxLineLength: 4 << 20}
	conn, err := transport.Connect(ctx)
	if err != nil {
		return nil, errors.Join(err, closeInput())
	}
	return conn, nil
}
