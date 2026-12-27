// Purpose: Check upgrade advice without modifying private instructions.
// Pattern: Public invocation examples against an active declaration.
// Usage: Prompt package tests.
// Related: internal/agent/prompt/contracts.go.
package prompt

import (
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func TestCustomToolGuidance(t *testing.T) {
	catalog := codemode.Catalog{Shared: codemode.Child, Tools: []tool.Definition{{Name: "read_file", Native: true}}}
	surface := catalog.SizedDefinition(catalog.DefinitionBytes()).Description
	if Conflicts(`await tools.io({action:"read",path:"notes"}); await tools.swarm({action:"ask",message:"Which version?"})`, surface) || Conflicts("history label io.read", surface) {
		t.Fatal("valid tool guidance triggered an upgrade warning")
	}
	for _, legacy := range []string{"tools.io.read({path: path})", "catalog.search()", "tools.leave_team()", `tools.swarm({action:"report"})`} {
		if !Conflicts(legacy, surface) {
			t.Errorf("missing upgrade warning for %s", legacy)
		}
	}
}
