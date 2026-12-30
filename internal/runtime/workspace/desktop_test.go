// Purpose: Verify that installation alone cannot give a terminal workspace desktop access.
// Pattern: Capability checks at the shared executor boundary.
// Usage: go test ./internal/runtime/workspace
// Related: internal/runtime/workspace/workspace.go, internal/tools/local/prepare.go.
package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/desktop/bundle"
)

func TestDesktopRequiresWorkspaceOptIn(t *testing.T) {
	t.Setenv("MECA_DESKTOP", "project")
	home := t.TempDir()
	state := filepath.Join(home, ".meca")
	path := bundle.Path(state)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if !bundle.Available(state) {
		t.Skip("no desktop bundle for this platform")
	}
	w := New(t.TempDir(), home, state, &credentials.Vault{State: state}, nil, nil)
	defer w.Close()
	for _, enabled := range []bool{false, true} {
		if enabled {
			w.EnableDesktop = true
		}
		executor, err := w.Tools(nil)
		if err != nil {
			t.Fatal(err)
		}
		offered := false
		for _, definition := range executor.Definitions() {
			if definition.Name == tool.Desktop {
				offered = true
			}
		}
		_, err = executor.Prepare(t.Context(), policy.System, tool.Call{Name: tool.Desktop, ID: "desktop", Arguments: []byte(`{"action":"windows"}`)})
		if closeErr := executor.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if offered != enabled || (err == nil) != enabled {
			t.Fatal(enabled, offered, err)
		}
	}
}
