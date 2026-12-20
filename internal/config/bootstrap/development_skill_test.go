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

func readDevelopmentSkills(t *testing.T, home string) {
	t.Helper()
	r := skills.New(t.TempDir(), home, skills.Options{Redact: func(s string) string { return s }, Check: func(string) error { return nil }})
	page, err := r.List(t.Context(), "", 32)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"architecture", "backend", "frontend", "design", "engineering"} {
		id := "meca:" + name
		found := false
		for _, item := range page.Items {
			if item.ID == id && !item.ManualOnly {
				found = true
				break
			}
		}
		if !found {
			t.Fatal("not discoverable", id)
		}
		doc, err := r.Load(t.Context(), instruction.Selector{ID: id}, false)
		if err != nil || doc.Name != name || doc.Revision == "" || doc.Body == "" {
			t.Fatal(id, err)
		}
	}
}

func TestBootstrapPreservesAndRestoresDevelopmentResources(t *testing.T) {
	home := t.TempDir()
	previous := filepath.Join(home, ".meca/skills/custom-review/SKILL.md")
	if err := os.MkdirAll(filepath.Dir(previous), 0700); err != nil {
		t.Fatal(err)
	}
	userSkill := []byte("---\nname: custom-review\ndescription: User-owned instructions.\n---\nKeep this skill.\n")
	if err := os.WriteFile(previous, userSkill, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Initialize(t.Context(), home); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(home, ".meca/skills/design")
	custom := []byte("User-owned motion guidance.\n")
	path := filepath.Join(directory, "references/ui/motion.md")
	if err := os.WriteFile(path, custom, 0600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(directory, "scripts/layout-check.js")
	customScript := []byte("// User-owned diagnostic.\n")
	if err := os.WriteFile(script, customScript, 0600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(home, ".meca/skills/backend/references/storage.md")
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	missingScript := filepath.Join(directory, "scripts/motion-check.js")
	if err := os.Remove(missingScript); err != nil {
		t.Fatal(err)
	}
	if _, err := Initialize(t.Context(), home); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(path); err != nil || string(body) != string(custom) {
		t.Fatal("edited reference changed during initialization", err)
	}
	if body, err := os.ReadFile(script); err != nil || string(body) != string(customScript) {
		t.Fatal("development diagnostic edit was overwritten", err)
	}
	if body, err := os.ReadFile(missing); err != nil || len(body) == 0 {
		t.Fatal("missing development resource was not restored", err)
	}
	if body, err := os.ReadFile(missingScript); err != nil || len(body) == 0 {
		t.Fatal("missing development diagnostic was not restored", err)
	}
	if body, err := os.ReadFile(previous); err != nil || string(body) != string(userSkill) {
		t.Fatal("previous user-owned skill was changed", err)
	}
}

func TestReinstallRefusesLinkedBuiltinSkill(t *testing.T) {
	home := t.TempDir()
	root, err := statefs.Open(filepath.Join(home, ".meca"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := Install(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "user-file")
	if err := os.WriteFile(outside, []byte("keep this content"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".meca/skills/architecture/SKILL.md")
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
	home := t.TempDir()
	root, err := statefs.Open(filepath.Join(home, ".meca"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state := filepath.Join(home, ".meca")
	path := filepath.Join(state, "skills", "backend", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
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
	matches, err := filepath.Glob(filepath.Join(state, "skill-backup-*", "backend", "SKILL.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("backups %v: %v", matches, err)
	}
	if data, err := os.ReadFile(matches[0]); err != nil || string(data) != personal {
		t.Fatalf("lost original: %q %v", data, err)
	}
	reader := skills.New(t.TempDir(), home, skills.Options{Redact: func(s string) string { return s }, Check: func(string) error { return nil }})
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
