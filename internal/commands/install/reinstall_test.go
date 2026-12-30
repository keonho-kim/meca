// Purpose: Verify reinstall refreshes bundled skill content while preserving independent user files.
// Pattern: Installation filesystem and skill-reader integration tests.
// Usage: go test ./internal/commands/install -run 'TestReinstall.*BuiltinSkill'.
// Related: internal/commands/install/install.go, internal/config/bootstrap/skills.go, internal/skills/reader.go.
package install

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/skills"
)

func TestReinstallPreservesUserStateAndRefreshesBuiltinSkills(t *testing.T) {
	o := options(t, "/bin/zsh")
	if _, err := Install(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(o.Home, ".meca")
	keys := filepath.Join(state, "credential-keys")
	if info, err := os.Stat(keys); err != nil || !info.IsDir() || !filemeta.Private(keys, info) {
		t.Fatalf("installation did not prepare private local keys: %v", err)
	}
	vault := &credentials.Vault{State: state}
	if err := vault.Set(t.Context(), "provider", "scope", "fixture-api-key"); err != nil {
		t.Fatal(err)
	}

	config, err := os.ReadFile(filepath.Join(state, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	preserved := map[string]string{
		"sessions/retained.db": "retained session",
		filepath.Join("prompts", string(prompt.Single), "system.md"): "custom prompt",
		"skills/personal/SKILL.md":                                   "user-owned guidance",
		"skills/architecture/local-notes.md":                         "personal notes",
	}
	for name, value := range preserved {
		path := filepath.Join(state, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	preserved["config.toml"] = string(config)
	root := filepath.Join(state, "skills")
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

	if _, err := Install(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	reopened := &credentials.Vault{State: state}
	if got, err := reopened.Get(t.Context(), "provider", "scope"); err != nil || got != "fixture-api-key" {
		t.Errorf("reinstall lost the credential: %v", err)
	}
	for name, want := range preserved {
		if body, err := os.ReadFile(filepath.Join(state, name)); err != nil || string(body) != want {
			t.Errorf("reinstall changed %s: %v", name, err)
		}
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
}
