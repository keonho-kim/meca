// Purpose: Verify only bounded project-root AGENTS.md instructions can enter model context.
// Pattern: Filesystem trust-boundary tests.
// Usage: go test ./internal/tools/local -run TestProjectInstructions.
// Related: internal/tools/local/instructions.go, internal/agent/prompt/prompt.go.
package local

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/prompt"
)

func TestProjectInstructions(t *testing.T) {
	e, root := testExecutor(t)
	if text, err := e.ProjectInstructions(context.Background()); err != nil || text != "" {
		t.Fatalf("missing file: %q %v", text, err)
	}
	path := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(path, []byte("Use tests. provider-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if text, err := e.ProjectInstructions(context.Background()); err != nil || text != "Use tests. [redacted]" {
		t.Fatalf("project rules: %q %v", text, err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("a", prompt.MaxInstructionsBytes+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ProjectInstructions(context.Background()); err == nil {
		t.Fatal("oversized instructions accepted")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "AGENTS.md")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ProjectInstructions(context.Background()); err == nil {
		t.Fatal("outside project instructions loaded")
	}
}

func TestProjectInstructionsAcceptsLargeFileAndMissingFile(t *testing.T) {
	e, root := testExecutor(t)
	path := filepath.Join(root, "AGENTS.md")
	content := strings.Repeat("Preserve project constraints.\n", 4096)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := e.ProjectInstructions(context.Background()); err != nil || got != content {
		t.Fatalf("large instructions: bytes=%d err=%v", len(got), err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got, err := e.ProjectInstructions(context.Background()); err != nil || got != "" {
		t.Fatalf("missing instructions: %q %v", got, err)
	}
}

func TestWorkspaceRecognizesGitWorktreeMarker(t *testing.T) {
	e, root := testExecutor(t)
	if !e.MissingGitMarker() {
		t.Fatal("unexpected Git marker in fresh project")
	}
	// A linked worktree uses a file. Its contents and target are private.
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: ../unavailable"), 0600); err != nil {
		t.Fatal(err)
	}
	if e.MissingGitMarker() {
		t.Fatal("linked worktree reported as missing")
	}
}
