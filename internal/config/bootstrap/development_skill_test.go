// Purpose: Verify the installed engineering skills and restoration of missing resources.
// Pattern: Installed skill contract tests through the real reader.
// Usage: go test ./internal/config/bootstrap -run "Bootstrap|Builtin".
// Related: internal/config/bootstrap/skills.go, internal/config/bootstrap/defaults, internal/skills/reader.go, internal/skills/resources.go.
package bootstrap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/skills/instruction"
)

func TestBootstrapPreservesEditsAndRestoresMissingSkillFiles(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".meca", "skills")
	const personal = "---\nname: custom-review\ndescription: User-owned instructions.\n---\nKeep this skill.\n"
	const own = "custom-review/SKILL.md"
	if err := os.MkdirAll(filepath.Join(root, "custom-review"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, own), []byte(personal), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Initialize(t.Context(), home); err != nil {
		t.Fatal(err)
	}
	const manifest = "create-skill/SKILL.md"
	edited := map[string]string{
		manifest:                         "---\nname: create-skill\ndescription: Custom authoring instructions\n---\nKeep this user edit.\n",
		"create-skill/note.txt":          "user resource",
		"design/references/ui/motion.md": "User-owned motion guidance.\n",
		"design/scripts/layout-check.js": "// User-owned diagnostic.\n",
	}
	for name, text := range edited {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	edited[own] = personal
	missing := []string{"backend/references/storage.md", "design/scripts/motion-check.js"}
	for _, name := range missing {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Initialize(t.Context(), home); err != nil {
		t.Fatal(err)
	}
	for name, want := range edited {
		if data, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(data) != want {
			t.Errorf("bootstrap changed %s: %v", name, err)
		}
	}
	for _, name := range missing {
		if data, err := os.ReadFile(filepath.Join(root, name)); err != nil || len(data) == 0 {
			t.Errorf("did not restore %s: %v", name, err)
		}
	}
	if err := os.Remove(filepath.Join(root, manifest)); err != nil {
		t.Fatal(err)
	}
	if _, err := Initialize(t.Context(), home); err != nil {
		t.Fatal(err)
	}
	reader := skills.New(t.TempDir(), home, skills.Options{Redact: func(s string) string { return s }, Check: func(string) error { return nil }})
	doc, err := reader.Load(t.Context(), instruction.Selector{ID: "meca:create-skill"}, false)
	if err != nil || doc.Name != "create-skill" || doc.Body == "" || doc.Revision == "" || doc.Source != "meca" || doc.Description == "" {
		t.Fatal("unreadable default skill", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "create-skill/note.txt")); err != nil || string(data) != "user resource" {
		t.Fatal("lost user resource", err)
	}
}

func skillState(t *testing.T) *os.Root {
	t.Helper()
	root, err := statefs.Open(filepath.Join(t.TempDir(), ".meca"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}

func TestReinstallRefusesLinkedBuiltinSkill(t *testing.T) {
	root := skillState(t)
	if err := Install(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "user-file")
	if err := os.WriteFile(outside, []byte("keep this content"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root.Name(), "skills/architecture/SKILL.md")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if err := Install(t.Context(), root); err == nil {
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
	root := skillState(t)
	state := root.Name()
	path := filepath.Join(state, "skills", "backend", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	// The former bundle name may now belong to a personal skill.
	legacy := filepath.Join(state, "skills", "development", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(legacy), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	const personal = "personal backend guidance"
	if err := os.WriteFile(path, []byte(personal), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Install(t.Context(), root); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := os.ReadFile(legacy); err != nil || string(data) != "mine" {
		t.Fatal("unowned skill retired", err)
	}
	matches, err := filepath.Glob(filepath.Join(state, "skill-backup-*", "backend", "SKILL.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("backups %v: %v", matches, err)
	}
	if data, err := os.ReadFile(matches[0]); err != nil || string(data) != personal {
		t.Fatalf("lost original: %q %v", data, err)
	}
	reader := skills.New(t.TempDir(), filepath.Dir(state), skills.Options{Redact: func(s string) string { return s }, Check: func(string) error { return nil }})
	if _, err := reader.Load(t.Context(), instruction.Selector{ID: "meca:backend"}, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("local edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "skills-manifest.json"), []byte(`{"version":1,"bundle":"invalid","files":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Install(t.Context(), root); err == nil {
		t.Fatal("accepted a damaged ownership manifest")
	}
	if body, err := os.ReadFile(path); err != nil || string(body) != "local edit" {
		t.Fatalf("changed after rejected manifest: %q %v", body, err)
	}
}
