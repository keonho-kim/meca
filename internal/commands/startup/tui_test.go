//go:build tui

// Purpose: Keep tui startup usable for terminal work and reject every server entry.
// Pattern: Distribution-specific startup boundary test.
// Usage: GOFLAGS=-tags=tui go test ./internal/commands/startup -run TestTUI.
// Related: internal/commands/startup/server.go, cmd/meca/server_tui.go.
package startup

import (
	"strings"
	"testing"
)

func TestTUIRejectsServer(t *testing.T) {
	for _, args := range [][]string{{"--server"}, {"--server=false"}, {"--server", "--ui"}, {"--listen", "127.0.0.1:0"}} {
		if _, err := Parse(args, t.TempDir()); err == nil || !strings.Contains(err.Error(), "server") {
			t.Fatalf("tui accepted server input: %v: %v", args, err)
		}
	}
}

func TestTUIRetainsTerminalAndCLI(t *testing.T) {
	project := t.TempDir()
	for _, args := range [][]string{nil, {"--print", "hello"}, {"--format", "json", "hello"}} {
		mode, err := Parse(args, project)
		if err != nil || mode.Server || mode.Project == "" {
			t.Fatal(args, mode, err)
		}
	}
}
