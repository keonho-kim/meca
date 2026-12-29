// Purpose: Check that WebFetch is hidden and unavailable when its runtime is unavailable.
// Pattern: Catalog and execution admission regression.
// Usage: go test ./internal/tools/local -run TestWebFetchAvailability.
// Related: internal/tools/local/catalog.go, internal/tools/local/webfetch.go.
package local

import (
	"os"
	"path/filepath"
	"testing"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/browser"
)

func TestWebFetchAvailability(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		available  bool
	}{
		{"installed", executable, true},
		{"missing browser", filepath.Join(t.TempDir(), "missing-chrome"), false},
		{"no reader", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var options Options
			if tc.path != "" {
				t.Setenv("MECA_BROWSER_EXECUTABLE", tc.path)
				client := browser.NewEngine()
				defer client.Close()
				options.Browser = client
			}
			home := t.TempDir()
			e, err := NewExecutor(t.TempDir(), home, filepath.Join(home, ".meca"), func(value string) string { return value }, options)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			listed := false
			for _, definition := range e.Definitions() {
				if definition.Name == toolapi.WebFetch {
					listed = true
					break
				}
			}
			op, err := e.Prepare(t.Context(), policy.System, call(toolapi.WebFetch, `{"url":"https://example.org/docs"}`))
			defer toolapi.Release(op)
			if listed != tc.available || (op != nil) != tc.available || (err == nil) != tc.available {
				t.Fatal("catalog and preparation must follow reader availability", listed, err)
			}
		})
	}
}
