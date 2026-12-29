// Purpose: Verify Windows stdio MCP connection closure and child reaping.
// Pattern: Build-selected platform adapter.
// Usage: Use the test executable as a local EOF-driven server.
// Related: internal/mcp/command_windows.go.
package mcp

import (
	"context"
	"io"
	"os"
	"os/exec"
	"testing"
)

func TestWindowsMCP(t *testing.T) {
	if os.Getenv("MECA_TEST_MCP_CHILD") == "1" {
		_, err := io.Copy(io.Discard, os.Stdin)
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestWindowsMCP$")
	cmd.Env = []string{"MECA_TEST_MCP_CHILD=1"}
	conn, err := commandTransport(cmd).Connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
		t.Fatal("server not joined", cmd.ProcessState)
	}
}
