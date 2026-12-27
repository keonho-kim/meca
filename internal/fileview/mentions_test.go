// Purpose: Verify live project mentions across tree changes and permission changes.
// Pattern: Guarded filesystem behavior tests.
// Usage: Run go test -race ./internal/fileview.
// Related: internal/fileview/mentions.go, internal/fileview/mention_index.go.
package fileview

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/keonho-kim/meca/internal/policy"
)

func TestMentionsFollowNestedChangesAndCurrentVisibility(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.Mkdir("src", 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"src/File", "src/file2"} {
		if err := root.WriteFile(name, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	hidden := ""
	reader := NewGuarded(dir, nil, func(_ policy.Scope, path string) (Target, error) {
		if path == hidden {
			return Target{}, os.ErrPermission
		}
		return Target{Root: root, Relative: path}, nil
	}, nil)
	check := func(query string, want ...Entry) {
		t.Helper()
		got, err := reader.Suggestions(t.Context(), query)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("query %q got %v %v, want %v", query, got, err, want)
		}
	}
	check("rc/F", Entry{Name: "src/File"})
	hidden = "src/File"
	check("File")
	if err := root.Rename("src/file2", "src/File2"); err != nil {
		t.Fatal(err)
	}
	check("File", Entry{Name: "src/File2"})
	if err := root.Rename("src", "renamed"); err != nil {
		t.Fatal(err)
	}
	if err := root.Symlink("renamed", "src"); err != nil {
		t.Fatal(err)
	}
	check("src/")
	check("renamed/F", Entry{Name: "renamed/File"}, Entry{Name: "renamed/File2"})
}

func TestCancelledMentionDoesNotBlockNextLookup(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile("note", nil, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered := make(chan struct{})
	var once sync.Once
	reader := NewGuarded(dir, nil, func(_ policy.Scope, path string) (Target, error) {
		once.Do(func() { close(entered); <-ctx.Done() })
		return Target{Root: root, Relative: path}, nil
	}, nil)
	done := make(chan error, 1)
	go func() { _, err := reader.Suggestions(ctx, "n"); done <- err }()
	<-entered
	cancel()
	got, err := reader.Suggestions(t.Context(), "note")
	if !errors.Is(<-done, context.Canceled) || err != nil || len(got) != 1 || got[0].Name != "note" {
		t.Fatal(got, err)
	}
}
