// Purpose: Verify directory creation and effect receipts.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tools/local.
// Related: internal/fileview/directory_create.go, internal/tools/local/filesystem/paths.go, internal/tools/local/mutations.go.
package local

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/policy"
)

func TestExplicitFolderCreation(t *testing.T) {
	home := t.TempDir()
	project, state := filepath.Join(home, "project"), filepath.Join(home, ".meca")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	executor, err := NewExecutor(project, home, state, func(s string) string { return s }, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer executor.Close()
	settings := policy.System
	path, err := executor.Files.CreateDirectory(t.Context(), settings, home, "새 프로젝트")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() || !filemeta.Private(path, info) {
		t.Fatal("new directory was not created privately", err)
	}
	if _, err := executor.Files.CreateDirectory(t.Context(), settings, home, "새 프로젝트"); err == nil {
		t.Fatal("existing folder was overwritten")
	}
	for _, name := range []string{"", " ", ".", "..", "nested/name", "nested\\name", ".meca", ".ssh"} {
		if _, err := executor.Files.CreateDirectory(t.Context(), settings, home, name); err == nil {
			t.Errorf("unsafe folder name accepted: %q", name)
		}
	}
	private := filepath.Join(home, ".ssh")
	if err := os.Mkdir(private, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "private-alias")
	if err := os.Symlink(private, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := executor.Files.CreateDirectory(t.Context(), settings, alias, "blocked"); err == nil {
		t.Fatal("a symlink bypassed the protected parent boundary")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := executor.Files.CreateDirectory(ctx, settings, home, "cancelled"); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled creation was not rejected", err)
	}
	if _, err := os.Stat(filepath.Join(home, "cancelled")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cancelled creation changed the filesystem", err)
	}
}

func TestCreationReceipt(t *testing.T) {
	e, _ := testExecutor(t)
	settings := policy.System
	for _, tc := range []struct {
		name, args, want string
		size             bool
	}{
		{"create_directory", `{"path":"project"}`, "Created directories: 1", false},
		{"write_file", `{"path":"project/empty","content":""}`, "(0 bytes)", true},
	} {
		op, err := e.Prepare(context.Background(), settings, call(tc.name, tc.args))
		if err != nil {
			t.Fatal(err)
		}
		result, err := op.Execute(context.Background())
		if err != nil || result.Failed || !strings.Contains(result.Summary, tc.want) {
			t.Fatalf("%+v %v", result, err)
		}
		var receipt struct {
			Action string
			Size   *int `json:"size_bytes"`
		}
		if err := json.Unmarshal(result.Content, &receipt); err != nil {
			t.Fatal(err)
		}
		if receipt.Action != tc.name || tc.size && (receipt.Size == nil || *receipt.Size != 0) {
			t.Fatalf("ambiguous creation receipt: %s", result.Content)
		}
	}
}
