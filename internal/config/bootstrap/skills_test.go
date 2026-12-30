// Purpose: Verify default skill publication, privacy and preservation during initialization.
// Pattern: Filesystem contract tests.
// Usage: go test ./internal/config/bootstrap -run 'TestBootstrap.*Skill|TestConcurrentBootstrap'.
// Related: internal/config/bootstrap/skills.go, internal/config/bootstrap/bootstrap.go, internal/skills/reader.go.
package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/keonho-kim/meca/internal/config/statefs"
)

type skillLeaseWait struct {
	context.Context
	waiting chan struct{}
	once    sync.Once
}

func (c *skillLeaseWait) Done() <-chan struct{} {
	c.once.Do(func() { close(c.waiting) })
	return c.Context.Done()
}

func TestBootstrapRejectsSkillDirectoryReplacedWhileWaiting(t *testing.T) {
	root, err := statefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	skills, _, err := openPrivateDirectory(root, "skills")
	if err != nil {
		t.Fatal(err)
	}
	defer skills.Close()
	lease, err := statefs.Lease(skills, true)
	if err != nil {
		t.Fatal(err)
	}
	release := sync.OnceValue(lease.Close)
	defer release()
	ctx, cancel := context.WithCancel(t.Context())
	wait := &skillLeaseWait{Context: ctx, waiting: make(chan struct{})}
	finished := make(chan struct{})
	var bootErr error
	go func() {
		bootErr = bootstrapSkills(wait, root, false)
		close(finished)
	}()
	defer func() {
		cancel()
		<-finished
	}()
	select {
	case <-wait.waiting:
	case <-finished:
		t.Fatalf("bootstrap did not wait for the held lease: %v", bootErr)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := root.Rename("skills", "previous"); err != nil {
		t.Fatal(err)
	}
	if err := root.Mkdir("skills", 0700); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	<-finished
	if bootErr == nil {
		t.Fatal("bootstrap accepted a directory replaced while it waited")
	}
	for _, name := range []string{"skills", "previous"} {
		entries, err := os.ReadDir(filepath.Join(root.Name(), name))
		if err != nil || len(entries) != 0 {
			t.Fatalf("published into %s after its identity changed: %v %v", name, entries, err)
		}
	}
}

func TestBootstrapRejectsUnsafeSkillDirectories(t *testing.T) {
	for _, name := range []string{
		"skills",
		"skills/create-skill",
		"skills/design/assets/examples/previews",
	} {
		for _, kind := range []string{"file", "symlink"} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				home, target := t.TempDir(), t.TempDir()
				path := filepath.Join(home, ".meca", name)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				var err error
				if kind == "symlink" {
					err = os.Symlink(target, path)
				} else {
					err = os.WriteFile(path, []byte("preserve this file"), 0600)
				}
				if err != nil {
					t.Fatal(err)
				}
				if _, err := Initialize(t.Context(), home); err == nil {
					t.Fatal("accepted an unsafe skill directory")
				}
				if name != "skills" {
					installed := filepath.Join(home, ".meca/skills/architecture/SKILL.md")
					if _, err := os.Lstat(installed); !os.IsNotExist(err) {
						t.Fatalf("published a sibling bundle before rejecting the conflicting directory: %v", err)
					}
				}
				entries, err := os.ReadDir(target)
				if err != nil || len(entries) != 0 {
					t.Fatalf("wrote through the skill link: %v %v", entries, err)
				}
				if kind == "file" {
					body, err := os.ReadFile(path)
					if err != nil || string(body) != "preserve this file" {
						t.Fatalf("replaced the existing file: %q %v", body, err)
					}
				}
			})
		}
	}
}
