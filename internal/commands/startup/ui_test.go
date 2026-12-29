//go:build !tui && !server

// Purpose: Verify the embedded UI is an explicit server-only startup mode.
// Pattern: Startup boundary contract test.
// Usage: go test ./internal/commands/startup -run TestUI.
// Related: internal/commands/startup/server.go.
package startup

import "testing"

func TestUIRequiresServer(t *testing.T) {
	if _, err := Parse([]string{"--ui"}, t.TempDir()); err == nil {
		t.Fatal("UI must require --server")
	}
	mode, err := Parse([]string{"--server", "--ui"}, t.TempDir())
	if err != nil || !mode.ServerOptions.UI {
		t.Fatalf("server UI selection: %+v %v", mode, err)
	}
}

func TestDesktopIsLocalAndIndependent(t *testing.T) {
	dir := t.TempDir()
	m, err := Parse([]string{dir, "--desktop"}, dir)
	if err != nil || !m.Desktop || !m.Server || !m.ServerOptions.UI || m.ServerOptions.Listen != "127.0.0.1:0" {
		t.Fatal(m, err)
	}
	for _, arg := range []string{"--server", "--external-host", "--listen=0.0.0.0:8787", "-p", "--token-file=token"} {
		if _, err := Parse([]string{"--desktop", arg}, dir); err == nil {
			t.Fatalf("accepted %s", arg)
		}
	}
}
