// Purpose: Protect user instructions, incomplete drafts and live command identities in memory.
// Pattern: Projection contract tests.
// Usage: go test ./internal/storage/history -run TestCompaction.
// Related: internal/storage/history/compaction.go.
package history

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/team/source"
)

func TestCompactionDoesNotInventExitCodesForActiveCommands(t *testing.T) {
	for _, status := range []string{"waiting", "running", "finalizing"} {
		f := ExecutionFact{Name: "execute_command", Status: "tool_succeeded", CommandID: "cmd_active", Process: status}
		if r := f.Record(1); strings.Contains(r.Text, "exit=") || !strings.Contains(r.Text, "cmd_active") {
			t.Fatal("active command no longer identifiable", r)
		}
	}
}

func TestCompactionDistinguishesSpeechFromEvidence(t *testing.T) {
	for _, tc := range []struct {
		m    model.Message
		role string
	}{
		{model.Message{Role: "user", Content: "Create only README.md now"}, "user"},
		{model.Message{Role: "assistant", Content: "A finding", Reasoning: "private"}, "assistant"},
		{model.Message{Role: "assistant", Content: "All files have been created", Incomplete: true}, "unfinished_assistant_draft"},
		{model.Message{Role: "system", Source: &source.Public{Author: "Hana", Kind: "team_discussion"}, Content: "Use the existing API"}, "peer"},
		{model.Message{Role: "system", Source: &source.Public{Author: "Hana", Kind: "team_observation"}, Content: "Raw peer tool evidence"}, ""},
		{model.Message{Role: "tool", Content: "Raw tool evidence"}, ""},
	} {
		r := Speech(1, tc.m)
		if r.Role != tc.role || (tc.role == "" && r.Text != "") || (tc.role != "" && r.Text != tc.m.Content) {
			t.Fatal(r)
		}
	}
}
