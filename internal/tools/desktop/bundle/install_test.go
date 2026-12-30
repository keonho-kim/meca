// Purpose: Exercise offline desktop bundle installation and independent sidecar validation.
// Pattern: Small local release archive with an in-memory transport.
// Usage: Run go test ./internal/tools/desktop/bundle.
// Related: internal/tools/desktop/bundle/install.go, internal/nativeruntime/download.go.
package bundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/nativeruntime"
)

type archiveSource []byte

func (a archiveSource) RoundTrip(_ *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(a)), ContentLength: int64(len(a))}, nil
}

func TestInstallDesktopPair(t *testing.T) {
	const helper = "desktop-helper" + nativeruntime.Suffix
	const worker = "worker content"
	const sidecar = "helper content"
	var data bytes.Buffer
	compressed := gzip.NewWriter(&data)
	wr := tar.NewWriter(compressed)
	for filename, body := range map[string]string{helperName: worker, helper: sidecar} {
		if err := wr.WriteHeader(&tar.Header{Name: filename, Size: int64(len(body)), Mode: 0700}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(wr, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := wr.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	digest := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	a := asset{target: "local", helper: helper, archive: digest(data.Bytes()), exe: digest([]byte(worker)), sidecar: digest([]byte(sidecar))}
	client := &http.Client{Transport: archiveSource(data.Bytes())}
	state := t.TempDir()
	for _, bad := range []asset{
		{target: a.target, helper: helper, archive: a.archive, exe: a.exe, sidecar: a.exe},
		{target: a.target, helper: "unrelated", archive: a.archive, exe: a.exe, sidecar: a.sidecar},
	} {
		if _, err := bad.install(t.Context(), state, client); err == nil {
			t.Fatal("accepted the wrong helper")
		}
		if _, err := os.Stat(a.directory(state)); !os.IsNotExist(err) {
			t.Fatal("incomplete extension published")
		}
	}
	path, err := a.install(t.Context(), state, client)
	if err != nil {
		t.Fatal(err)
	}
	if notice, err := os.ReadFile(filepath.Join(filepath.Dir(path), "LICENSE")); err != nil || !bytes.Equal(notice, license) {
		t.Fatal("license missing", err)
	}
	client.Transport = archiveSource(nil)
	if again, err := a.install(t.Context(), state, client); err != nil || again != path {
		t.Fatal("failed offline reuse", err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), helper), []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := a.install(t.Context(), state, client); err == nil {
		t.Fatal("modified sidecar accepted")
	}
}
