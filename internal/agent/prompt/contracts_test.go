// Purpose: Check upgrade advice without modifying private instructions.
// Pattern: Public invocation examples against an active declaration.
// Usage: Prompt package tests.
// Related: internal/agent/prompt/contracts.go.
package prompt

import "testing"

func TestCustomToolGuidance(t *testing.T) {
	const surface = `declare const tools: {
io(args:{action:"read";path:string}):Promise<string>;
swarm(args:{action:"ask";message:string}):Promise<void>;
};`
	if Conflicts(`await tools.io({action:"read",path:"notes"}); await tools.swarm({action:"ask",message:"Which version?"})`, surface) || Conflicts("history label io.read", surface) {
		t.Fatal("valid tool guidance triggered an upgrade warning")
	}
	for _, legacy := range []string{"tools.io.read({path: path})", "catalog.search()", "tools.leave_team()", `tools.swarm({action:"report"})`} {
		if !Conflicts(legacy, surface) {
			t.Errorf("missing upgrade warning for %s", legacy)
		}
	}
}
