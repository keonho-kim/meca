// Purpose: Verify repeatable bootstrap preserves user settings and refuses symlink state.
// Pattern: Filesystem behavior tests.
// Usage: go test ./internal/config/bootstrap -run TestBootstrap.
// Related: internal/config/bootstrap/bootstrap.go.
package bootstrap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/skills/instruction"
)

func TestBootstrap(t *testing.T) {
	home := t.TempDir()
	directory := filepath.Join(home, ".meca")
	if _, err := Initialize(t.Context(), home); err != nil {
		t.Fatal(err)
	}
	content := []byte("[ui]\ncolumn_width=32\n")
	if err := os.WriteFile(filepath.Join(directory, config.Filename), content, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Initialize(t.Context(), home)
	if err != nil || c.UI.ColumnWidth != 32 {
		t.Fatalf("overwrote configuration: %+v %v", c, err)
	}
	other := t.TempDir()
	if err := os.Symlink(directory, filepath.Join(other, ".meca")); err != nil {
		t.Fatal(err)
	}
	if _, err := Initialize(t.Context(), other); err == nil {
		t.Fatal("accepted symlink state")
	}
	sessions := filepath.Join(directory, "sessions")
	info, err := os.Lstat(sessions)
	if err != nil || !info.IsDir() || !filemeta.Private(sessions, info) {
		t.Fatalf("session directory: %v %v", info, err)
	}
	if err := os.Remove(sessions); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), sessions); err != nil {
		t.Fatal(err)
	}
	if _, err := Initialize(t.Context(), home); err == nil {
		t.Fatal("accepted symlink session directory")
	}
}

func TestConcurrentBootstrapPublishesCompleteConfiguration(t *testing.T) {
	home := t.TempDir()
	const writers = 2
	results := make(chan error, writers)
	for range writers {
		go func() { _, err := Initialize(t.Context(), home); results <- err }()
	}
	for range writers {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	for name, mode := range map[string]os.FileMode{
		"skills": 0700, "skills/create-skill": 0700, "skills/create-skill/SKILL.md": 0600,
	} {
		info, err := os.Lstat(filepath.Join(home, ".meca", name))
		if err != nil || !filemeta.Private(filepath.Join(home, ".meca", name), info) || info.IsDir() != (mode == 0700) {
			t.Fatalf("%s: %v %v", name, info, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".agents")); !os.IsNotExist(err) {
		t.Fatalf("bootstrap changed the shared skill directory: %v", err)
	}
	r := skills.New(t.TempDir(), home, skills.Options{Redact: func(s string) string { return s }, Check: func(string) error { return nil }})
	page, err := r.List(t.Context(), "", 32)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"create-skill", "architecture", "backend", "frontend", "design", "engineering"} {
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
		if err != nil || doc.Name != name || doc.Source != "meca" || doc.Description == "" || doc.Revision == "" || doc.Body == "" {
			t.Fatal(id, err)
		}
	}
}
