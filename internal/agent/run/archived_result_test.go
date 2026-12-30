// Purpose: Restore a computed result after the original task has completed.
// Pattern: One isolated execution against the journal and History API.
// Usage: Run the agent tests without a provider.
// Related: internal/agent/context/archive.go, internal/storage/sqlite/tool_history.go.
package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchivedCalculation(t *testing.T) {
	r := historyRunner(t)
	root := r.ProjectRoot
	if err := os.WriteFile(filepath.Join(root, "sample"), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`const {value}=await tools.io({action:"read",path:"sample"});return value.text.repeat(512)`), "done", "inspect"}}
	r.Generator = g
	for _, q := range []string{"calculate", "retrieve the computation"} {
		if _, err := r.Run(t.Context(), q, emit); err != nil {
			t.Fatal(err)
		}
	}
	refs := savedResults(g.requests[2])
	if len(refs) != 1 {
		t.Fatalf("expected one archived result, got %v", refs)
	}
	g.replies = append(g.replies, codeCall("const {value}="+refs[0]+";return value.result"), "restored")
	if _, err := r.Run(t.Context(), "restore", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[4]), strings.Repeat("abc", 512)) {
		t.Fatal("computed value not recovered")
	}
}
