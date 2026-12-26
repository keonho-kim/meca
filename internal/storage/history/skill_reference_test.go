// Purpose: Prevent skill bodies from being replayed as user instructions in memory.
// Pattern: Projection behavior test.
// Usage: go test ./internal/storage/history.
// Related: internal/storage/history/compaction.go.
package history

import (
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
)

func TestSkillReferenceCompaction(t *testing.T) {
	m := model.Message{Role: "tool", ToolName: "read_skill_file", Content: `{"text":"reference-instruction-canary"}`}
	if r := Speech(1, m); r.Text != "" {
		t.Fatal("skill body leaked into summary")
	}
}
