//go:build !windows

// Purpose: Wire stdio sessions to the MCP SDK process transport.
// Pattern: Build-selected platform adapter.
// Usage: The workspace owns the client until disconnect.
// Related: internal/mcp/client.go.
package mcp

import (
	"os/exec"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func commandTransport(cmd *exec.Cmd) sdk.Transport {
	return &sdk.CommandTransport{Command: cmd, TerminateDuration: time.Second, MaxLineLength: 4 << 20}
}
