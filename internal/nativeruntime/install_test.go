// Purpose: Verify staged worker installation, reuse and conservative pruning.
// Pattern: Real private state with small synthetic compressed binaries.
// Usage: Run go test ./internal/nativeruntime. No worker is executed.
// Related: internal/nativeruntime/install.go, internal/nativeruntime/prune.go.
package nativeruntime

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/keonho-kim/meca/internal/config/statefs"
)

func worker(t *testing.T, text string) *Binary {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &Binary{Name: "compiler", File: "worker", Digest: fmt.Sprintf("%x", sha256.Sum256([]byte(text))), Compressed: buf.Bytes(), Notices: map[string][]byte{"NOTICE": []byte("notice")}}
}

func TestPublishVerifiedWorker(t *testing.T) {
	home := t.TempDir()
	b := worker(t, "version one")
	target := filepath.Join(home, statefs.DirectoryName, "runtime", b.Name+"-"+b.Digest)
	data := b.Compressed
	b.Compressed = worker(t, "corrupt").Compressed
	if _, err := b.Resolve(t.Context(), home); err == nil {
		t.Fatal("accepted a different worker")
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("failed installation became visible", err)
	}
	b.Compressed = data
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			name, err := b.Resolve(t.Context(), home)
			if err != nil || filepath.Dir(name) != target {
				t.Error("resolve", name, err)
			}
		})
	}
	wg.Wait()
	name := filepath.Join(target, b.File+Suffix)
	var v Verification
	if err := v.Check(name, b.Digest); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(target, "NOTICE")); err != nil || string(got) != "notice" {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("version two"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Resolve(t.Context(), home); err == nil || v.Check(name, b.Digest) == nil {
		t.Fatal("cached verification survived replacement")
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(target, "other")
	if err := os.WriteFile(other, []byte("version one"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, name); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	if _, err := b.Resolve(t.Context(), home); err == nil || v.Check(name, b.Digest) == nil {
		t.Fatal("accepted an alias as a worker")
	}
}

func TestPruneRetainsUnknownAndModifiedWorkers(t *testing.T) {
	home := t.TempDir()
	install := func(content string) string {
		t.Helper()
		path, err := worker(t, content).Resolve(t.Context(), home)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	unused, modified, shared, current := install("unused"), install("modified"), install("shared"), install("current")
	if err := os.WriteFile(modified, []byte("user version"), 0700); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(filepath.Dir(shared), "user.txt")
	if err := os.WriteFile(extra, nil, 0600); err != nil {
		t.Fatal(err)
	}
	state, err := os.OpenRoot(filepath.Join(home, statefs.DirectoryName))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	worker(t, "current").Prune(state)
	if _, err := os.Stat(filepath.Dir(unused)); !os.IsNotExist(err) {
		t.Fatal("obsolete runtime retained", err)
	}
	for _, path := range []string{current, modified, shared, extra} {
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
	}
}
