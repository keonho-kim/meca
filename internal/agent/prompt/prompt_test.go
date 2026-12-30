// Purpose: Verify project instructions remain in every fresh bounded model context.
// Pattern: Prompt contract tests.
// Usage: go test ./internal/agent/prompt.
// Related: internal/agent/prompt/prompt.go.
package prompt

import (
	"strings"
	"testing"
)

func TestProjectRulesAndBounds(t *testing.T) {
	text, err := Compose("shared rule", "project rule")
	if err != nil || !strings.Contains(text, "shared rule") || !strings.Contains(text, "project rule") {
		t.Fatalf("instructions: %s %v", text, err)
	}
	if _, err := Compose(Defaults().System, strings.Repeat("a", MaxInstructionsBytes+1)); err == nil {
		t.Fatal("silently truncated project instructions")
	}
}

func TestAbsentProjectInstructionsAddNoPromptBlock(t *testing.T) {
	for _, instructions := range []string{"", " \n\t"} {
		text, err := Compose("Task rules", instructions)
		if err != nil || !strings.HasPrefix(text, "Task rules") || strings.Contains(text, "AGENTS.md") {
			t.Fatalf("empty instructions produced metadata: %q %v", text, err)
		}
	}
}
