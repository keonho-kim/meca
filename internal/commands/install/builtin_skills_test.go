// Purpose: Verify reinstall refreshes bundled skill content while preserving independent user files.
// Pattern: Installation filesystem and skill-reader integration tests.
// Usage: go test ./internal/commands/install -run 'TestReinstall.*BuiltinSkill'.
// Related: internal/commands/install/install.go, internal/config/bootstrap/skills.go, internal/skills/reader.go.
package install

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/skills/instruction"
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
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("refreshed skill permissions: %v %v", info, err)
		}
	}
	reader := skills.New(t.TempDir(), o.Home, skills.Options{
		Redact: func(s string) string { return s }, Check: func(string) error { return nil },
	})
	for _, name := range []string{"architecture", "backend", "frontend", "design"} {
		doc, err := reader.Load(t.Context(), instruction.Selector{ID: "meca:" + name}, false)
		if err != nil || doc.Source != "meca" || doc.Body == "" {
			t.Fatalf("cannot load %s: %v", name, err)
		}
	}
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

func TestReinstallRefusesLinkedBuiltinSkill(t *testing.T) {
	o := options(t, "/bin/sh")
	if _, err := Install(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "user-file")
	if err := os.WriteFile(outside, []byte("keep this content"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(o.Home, ".meca/skills/architecture/SKILL.md")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(t.Context(), o); err == nil {
		t.Fatal("reinstall accepted a linked bundled skill")
	}
	body, err := os.ReadFile(outside)
	if err != nil || string(body) != "keep this content" {
		t.Fatalf("reinstall changed the linked target: %q %v", body, err)
	}
	target, err := os.Readlink(path)
	if err != nil || target != outside {
		t.Fatalf("reinstall replaced the linked skill: %q %v", target, err)
	}
}

func TestNewBuiltinPreservesCollidingPersonalFiles(t *testing.T) {
	o := options(t, "/bin/sh")
	state := filepath.Join(o.Home, ".meca")
	path := filepath.Join(state, "skills", "backend", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	const personal = "personal backend guidance"
	if err := os.WriteFile(path, []byte(personal), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := Install(t.Context(), o); err != nil {
			t.Fatal(err)
		}
	}
	matches, err := filepath.Glob(filepath.Join(state, "skill-backup-*", "backend", "SKILL.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("backups %v: %v", matches, err)
	}
	if data, err := os.ReadFile(matches[0]); err != nil || string(data) != personal {
		t.Fatalf("lost original: %q %v", data, err)
	}
	reader := skills.New(t.TempDir(), o.Home, skills.Options{Redact: func(s string) string { return s }, Check: func(string) error { return nil }})
	if _, err := reader.Load(t.Context(), instruction.Selector{ID: "meca:backend"}, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("local edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "skills-manifest.json"), []byte(`{"version":1,"bundle":"invalid","files":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(t.Context(), o); err == nil {
		t.Fatal("accepted a damaged ownership manifest")
	}
	if body, err := os.ReadFile(path); err != nil || string(body) != "local edit" {
		t.Fatalf("changed after rejected manifest: %q %v", body, err)
	}
}
