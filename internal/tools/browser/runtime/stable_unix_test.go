//go:build !windows

// Purpose: Exercise managed browser publication, offline reuse and rollback with executable /bin/sh fixtures.
// Pattern: Build-selected platform adapter.
// Usage: The fixtures simulate Chrome for Linux and require POSIX execution.
// Related: internal/tools/browser/runtime/version_unix.go.
package runtime

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type stableTransport struct {
	mu                 sync.Mutex
	version            string
	reported           string
	fail               bool
	metadata, archives int
}

func (f *stableTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	status := 200
	var body []byte
	value, _ := chromeAsset("linux", "arm64", f.version)
	if r.URL.String() == stableEndpoint {
		f.metadata++
		body, _ = json.Marshal(map[string]any{"channels": map[string]any{"Stable": map[string]any{"version": f.version, "downloads": map[string]any{"chrome": []map[string]string{{"platform": "linux-arm64", "url": value.url}}}}}})
	} else if r.URL.String() == value.url {
		f.archives++
		var buffer bytes.Buffer
		archive := zip.NewWriter(&buffer)
		header := &zip.FileHeader{Name: value.executable, Method: zip.Store}
		header.SetMode(0700)
		writer, _ := archive.CreateHeader(header)
		reported := f.reported
		if reported == "" {
			reported = f.version
		}
		fmt.Fprintf(writer, "#!/bin/sh\nprintf 'Google Chrome for Testing %s\\n'\n", reported)
		archive.Close()
		body = buffer.Bytes()
	} else {
		status = 404
	}
	if f.fail {
		status = 503
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: r}, nil
}
func (f *stableTransport) change(version, reported string, fail bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.version, f.reported, f.fail = version, reported, fail
}

func TestManagedStableUpdatesAndRollback(t *testing.T) {
	fixture := &stableTransport{version: "157.0.8103.78"}
	client := &http.Client{Transport: fixture}
	directory := t.TempDir()
	now := time.Now()
	first, err := managedChrome(t.Context(), client, directory, "linux", "arm64", now, true)
	if err != nil {
		t.Fatal(err)
	}
	defer first.close()
	fixture.change("157.0.8103.79", "", true)
	cached, err := managedChrome(t.Context(), client, directory, "linux", "arm64", now.Add(time.Hour), false)
	defer cached.close()
	if err != nil || cached.path != first.path || fixture.metadata != 1 {
		t.Fatal("warm cache fetched network", cached, err)
	}
	offline, err := managedChrome(t.Context(), client, directory, "linux", "arm64", now.Add(25*time.Hour), false)
	defer offline.close()
	if err != nil || offline.path != first.path {
		t.Fatal("offline update lost working browser", err)
	}
	fixture.change("157.0.8103.79", "wrong-version", false)
	failed, err := managedChrome(t.Context(), client, directory, "linux", "arm64", now.Add(50*time.Hour), false)
	defer failed.close()
	if err != nil || failed.path != first.path {
		t.Fatal("failed executable replaced working browser", err)
	}
	value, _ := chromeAsset("linux", "arm64", "157.0.8103.79")
	if _, err := os.Stat(filepath.Join(directory, "chrome", "versions", value.name)); !os.IsNotExist(err) {
		t.Fatal("unverified version published", err)
	}
	fixture.change("157.0.8103.79", "", false)
	updated, err := managedChrome(t.Context(), client, directory, "linux", "arm64", now.Add(75*time.Hour), false)
	defer updated.close()
	if err != nil || updated.path == first.path {
		t.Fatal("new stable not selected", updated, err)
	}
	if !executable(first.path) {
		t.Fatal("running version removed")
	}
	if err := os.WriteFile(filepath.Join(directory, "chrome", "current.json"), []byte(`{"Version":"../../outside"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := managedChrome(t.Context(), client, directory, "linux", "arm64", now, true); err == nil {
		t.Fatal("corrupt selection silently replaced")
	}
}

func TestConcurrentStableInstall(t *testing.T) {
	fixture := &stableTransport{version: "157.0.8103.78"}
	client := &http.Client{Transport: fixture}
	directory := t.TempDir()
	now := time.Now()
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			use, err := managedChrome(t.Context(), client, directory, "linux", "arm64", now, true)
			if err != nil {
				t.Error(err)
			}
			if err := use.close(); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if fixture.metadata != 1 || fixture.archives != 1 {
		t.Fatal("duplicate acquisition", fixture.metadata, fixture.archives)
	}
	entries, err := os.ReadDir(filepath.Join(directory, "chrome", "versions"))
	if err != nil || len(entries) != 1 {
		t.Fatal("partial stages retained", entries, err)
	}
}

func TestManagedBrowserAvailabilityUsesPublishedSelection(t *testing.T) {
	directory := t.TempDir()
	provider := &stableTransport{version: "157.0.8103.78"}
	client := &http.Client{Transport: provider}
	now := time.Now()
	if availableManagedChrome(directory, "linux", "arm64") {
		t.Fatal("a missing managed browser was advertised")
	}
	if _, err := managedChrome(t.Context(), client, directory, "linux", "arm64", now, false); fault.Code(err) != string(diag.FailedPrecondition) {
		t.Fatalf("opening without a managed browser should report missing dependencies: %v", err)
	}
	if provider.metadata != 0 || provider.archives != 0 {
		t.Fatal("opening attempted to provision a missing managed browser")
	}
	use, err := managedChrome(t.Context(), client, directory, "linux", "arm64", now, true)
	if err != nil {
		t.Fatal(err)
	}
	defer use.close()
	if !availableManagedChrome(directory, "linux", "arm64") {
		t.Fatal("the installed managed browser was not advertised")
	}
	if err := os.Remove(use.path); err != nil {
		t.Fatal(err)
	}
	if availableManagedChrome(directory, "linux", "arm64") {
		t.Fatal("the tool catalog retained a removed managed browser")
	}
}
