// Purpose: Verify native path guards and case-sensitive mentions with a Windows directory separator.
// Pattern: Build-selected platform adapter.
// Usage: Exercise actual Windows project and private directories.
// Related: internal/tools/local/filesystem/boundary.go.
package local

import (
	"github.com/keonho-kim/meca/internal/policy"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsProjectBoundaries(t *testing.T) {
	home := t.TempDir()
	project := filepath.Join(home, "나의 프로젝트")
	if err := os.MkdirAll(filepath.Join(project, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "src", "Home.go"), []byte("package main"), 0600); err != nil {
		t.Fatal(err)
	}
	e, err := NewExecutor(project, home, filepath.Join(home, ".meca"), func(s string) string { return s }, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for _, p := range []string{"~\\.MeCa\\secret", "~\\.SsH\\id", "C:relative", "~\\AppData\\Roaming\\Microsoft\\Credentials\\key", "src/Home.go:alternate", "src\\NUL"} {
		if _, err := e.resolve(policy.System, p); err == nil {
			t.Fatalf("accepted %s", p)
		}
	}
	got, err := e.Files.Suggestions(t.Context(), "src\\Hom")
	if err != nil || len(got) != 1 || got[0].Name != "src/Home.go" {
		t.Fatal(got, err)
	}
	if v, err := e.Files.Suggestions(t.Context(), "src\\hom"); err != nil || len(v) > 0 {
		t.Fatal(v, err)
	}
	ref, err := e.Files.Reference(t.Context(), policy.Directory, "src\\Home.go")
	if err != nil || ref.Path != "src/Home.go" {
		t.Fatal(ref, err)
	}
}
