// Purpose: Verify bootstrap publishes current private Markdown defaults and preserves user edits.
// Pattern: Filesystem behavior tests.
// Usage: go test ./internal/config/prompts -run TestPromptBootstrap.
// Related: internal/config/prompts/prompts.go, internal/agent/prompt/defaults.go.
package prompts_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/config/prompts"
	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/filemeta"
)

func TestPromptBootstrap(t *testing.T) {
	root := promptRoot(t)
	directory := root.Name()
	for _, profile := range []prompt.Profile{prompt.Single, prompt.Team, prompt.Swarm} {
		defaults := prompt.DefaultsFor(profile)
		got, err := prompts.LoadProfile(directory, profile)
		if err != nil || got != defaults {
			t.Fatalf("loading defaults for %s: %v", profile, err)
		}
		for name := range defaults.Files() {
			path := filepath.Join(directory, "prompts", string(profile), name)
			info, err := os.Stat(path)
			if err != nil || !filemeta.Private(path, info) {
				t.Fatalf("prompt permissions for %s: %v %v", path, info, err)
			}
		}
	}
	path := filepath.Join(directory, "prompts/single/system.md")
	if err := os.WriteFile(path, []byte("# My prompt\nKeep responses concise.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := prompts.Bootstrap(root); err != nil {
		t.Fatal(err)
	}
	templates, err := prompts.Load(directory)
	if err != nil || !strings.Contains(templates.System, "My prompt") {
		t.Fatalf("custom prompt lost: %+v %v", templates, err)
	}
	for _, profile := range []prompt.Profile{prompt.Team, prompt.Swarm} {
		got, err := prompts.LoadProfile(directory, profile)
		if err != nil || got != prompt.DefaultsFor(profile) {
			t.Fatalf("single edit affected %s: %v", profile, err)
		}
	}
}

func promptRoot(t *testing.T) *os.Root {
	t.Helper()
	root, err := statefs.Open(filepath.Join(t.TempDir(), statefs.DirectoryName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := prompts.Bootstrap(root); err != nil {
		t.Fatal(err)
	}
	return root
}
