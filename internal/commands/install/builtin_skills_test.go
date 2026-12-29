// Purpose: Verify reinstall refreshes bundled skill content while preserving independent user files.
// Pattern: Installation filesystem and skill-reader integration tests.
// Usage: go test ./internal/commands/install -run 'TestReinstall.*BuiltinSkill'.
// Related: internal/commands/install/install.go, internal/config/bootstrap/skills.go, internal/skills/reader.go.
package install

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/skills"
)

func TestReinstallRefreshesBuiltinSkills(t *testing.T) {
	o := options(t, "/bin/sh")
	if _, err := Install(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(o.Home, ".meca", "skills")
	original := map[string][]byte{}
	for _, name := range []string{
		"architecture/SKILL.md", "create-skill/SKILL.md",
		"architecture/references/team-workflow.md",
	} {
		path := filepath.Join(root, name)
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		original[name] = body
		if err := os.WriteFile(path, []byte("previous installed instructions\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"personal/SKILL.md", "architecture/local-notes.md"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("user-owned guidance\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Install(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	for name, expected := range original {
		path := filepath.Join(root, name)
		body, err := os.ReadFile(path)
		if err != nil || string(body) != string(expected) {
			t.Fatalf("reinstall did not publish the current bundled %s: %v", name, err)
		}
		info, err := os.Stat(path)
		if err != nil || !filemeta.Private(path, info) {
			t.Fatalf("refreshed skill permissions: %v %v", info, err)
		}
	}
	reader := skills.New(t.TempDir(), o.Home, skills.Options{Redact: func(s string) string { return s }, Check: func(string) error { return nil }})
	page, err := reader.ReadFile(t.Context(), "meca:architecture", "references/team-workflow.md", 0, skills.MaxResourceBytes, "")
	if err != nil || page.Text != string(original["architecture/references/team-workflow.md"]) {
		t.Fatalf("reader did not observe the refreshed reference: %+v %v", page, err)
	}
	for _, name := range []string{"personal/SKILL.md", "architecture/local-notes.md"} {
		body, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(body) != "user-owned guidance\n" {
			t.Fatalf("changed independent user resource %s: %v", name, err)
		}
	}
}
