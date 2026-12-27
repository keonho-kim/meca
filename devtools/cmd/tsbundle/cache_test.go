// Purpose: Verify that only intact runtime assets for the requested build can be reused.
// Pattern: Isolated cache round trip using the test executable as a native payload.
// Usage: go -C devtools test ./cmd/tsbundle
// Related: devtools/cmd/tsbundle/cache.go, devtools/cmd/tsbundle/assets.go.
package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBundleReuse(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "devtools")
	if err := os.Mkdir(work, 0755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	a := compilerFile(runtime.GOOS + "_" + runtime.GOARCH)
	if err := os.MkdirAll(a.dir, 0755); err != nil {
		t.Fatal(err)
	}
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = compressFile(a, io.LimitReader(f, 4096)); err != nil {
		t.Fatal(err)
	}
	sum, err := a.record("first")
	if err != nil {
		t.Fatal(err)
	}
	if a.cached("first") != sum || a.cached("changed") != "" {
		t.Fatal("only a matching build may reuse the payload")
	}
	wrong := compilerFile("linux_arm64")
	if wrong == a {
		wrong = compilerFile("linux_amd64")
	}
	if err := os.Rename(a.path(), wrong.path()); err != nil {
		t.Fatal(err)
	}
	if a.cached("first") != "" {
		t.Fatal("missing payload was accepted")
	}
	if _, err := wrong.record("first"); err == nil {
		t.Fatal("accepted a binary for a different platform")
	}
	if err = os.WriteFile(a.path(), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if a.cached("first") != "" {
		t.Fatal("damaged payload was accepted")
	}
}
