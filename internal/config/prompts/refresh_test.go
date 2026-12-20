// Purpose: Verify profile refresh replaces edits and protects linked targets.
// Pattern: Private filesystem behavior tests.
// Usage: go test ./internal/config/prompts -run TestRefresh.
// Related: internal/config/prompts/refresh.go, internal/config/prompts/prompts.go.
package prompts_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/config/prompts"
)

func TestRefreshReplacesEdits(t *testing.T) {
	for _, profile := range prompt.Profiles() {
		t.Run(string(profile), func(t *testing.T) {
			root := promptRoot(t)
			path := filepath.Join(root.Name(), "prompts", string(profile), "system.md")
			if err := os.WriteFile(path, []byte("custom prompt"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := prompts.Refresh(root); err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(path)
			if err != nil || string(body) != prompt.DefaultsFor(profile).System {
				t.Fatalf("edited prompt was not replaced: %v", err)
			}
		})
	}
}

func TestRefreshRefusesLinkedPrompt(t *testing.T) {
	root := promptRoot(t)
	outside := filepath.Join(t.TempDir(), "user-file")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root.Name(), "prompts/single/system.md")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if err := prompts.Refresh(root); err == nil {
		t.Fatal("refresh accepted a linked prompt")
	}
	body, err := os.ReadFile(outside)
	if err != nil || string(body) != "keep" {
		t.Fatal("refresh modified the linked target")
	}
}
