// Purpose: Check that desktop commands accept only their advertised fields.
// Pattern: Table-driven native contract test.
// Usage: go test ./internal/tools/local/catalog -run Desktop
// Related: internal/tools/local/catalog/desktop.go, internal/tools/local/catalog/arguments.go.
package catalog

import (
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

func TestDesktopActionContract(t *testing.T) {
	for _, tc := range []struct {
		args string
		ok   bool
	}{
		{`{"action":"launch","path":"app"}`, true},
		{`{"action":"fill","target":"@s:e1","value":""}`, true},
		{`{"action":"snapshot"}`, true},
		{`{"action":"scroll","target":"@s:e1","direction":"down"}`, true},
		{`{"action":"click","target":"@s:e1","path":"other"}`, false},
		{`{"action":"launch","path":"app","args":["--headed"]}`, false},
		{`{"action":"fill","target":"@s:e1"}`, false},
		{`{"action":"close","target":"third-party"}`, false},
	} {
		_, _, err := Parse(tool.Call{Name: tool.Desktop, ID: "desktop-call", Arguments: []byte(tc.args)})
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.args, err)
		}
	}
}
