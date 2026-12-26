// Purpose: Check upgrade advice without modifying private instructions.
// Pattern: Public invocation examples against an active declaration.
// Usage: Prompt package tests.
// Related: internal/agent/prompt/contracts.go.
package prompt

import "testing"

func TestCustomToolGuidance(t *testing.T) {
	const surface = `declare const tools: {
read(path:string):Promise<string>;
swarm(args:{action:"report";message:string}):Promise<void>;
};`
	if Conflicts(`await tools.read("notes"); await tools.swarm({action:"report",message:"done"})`, surface) ||
		!Conflicts("tools.leave_team()", surface) || !Conflicts(`tools.swarm({action:"leave"})`, surface) {
		t.Fatal("wrong custom tool warning")
	}
}
