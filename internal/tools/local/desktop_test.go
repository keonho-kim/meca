// Purpose: Bind a queued launch to the selected project executable, not just a pathname.
// Pattern: Prepare with real path policy and recheck without starting a desktop.
// Usage: Run go test ./internal/tools/local -run TestDesktopLaunchIdentity.
// Related: internal/tools/local/desktop.go, internal/tools/desktop/session.go.
package local

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/desktop/bundle"
)

func TestDesktopLaunchIdentity(t *testing.T) {
	t.Setenv("MECA_DESKTOP", "project")
	root, home := t.TempDir(), t.TempDir()
	state := filepath.Join(home, ".meca")
	e, err := NewExecutor(root, home, state, func(s string) string { return s }, Options{EnableDesktop: true})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	req := call(tool.Desktop, `{"action":"launch","path":"demo.exe"}`)
	ctx := t.Context()
	path := filepath.Join(root, "demo.exe")
	if err := os.WriteFile(path, []byte("first"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Prepare(ctx, policy.System, req); err == nil {
		t.Fatal("absent extension exposed")
	}
	// Installation metadata makes the action discoverable. No helper is run.
	helper := bundle.Path(state)
	if err := os.MkdirAll(filepath.Dir(helper), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helper, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Prepare(ctx, policy.Directory, req); err == nil {
		t.Fatal("desktop action in directory scope")
	}
	if _, err := e.Prepare(ctx, policy.System, call(tool.Desktop, `{"action":"launch","path":"../other.exe"}`)); err == nil {
		t.Fatal("outside project")
	}
	op, err := e.Prepare(ctx, policy.System, req)
	if err != nil {
		t.Fatal(err)
	}
	defer tool.Release(op)
	check := op.(*desktopOperation).executable
	if _, err := check(ctx); err != nil {
		t.Fatal("unchanged application rejected", err)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := check(ctx); err == nil {
		t.Fatal("replacement accepted as the prepared executable")
	}
}
