// Purpose: Verify release credentials, archive selection and verified downloads.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/commands/upgrade.
// Related: internal/commands/upgrade/release.go, internal/commands/upgrade/request.go, internal/commands/upgrade/credential.go.
package upgrade

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"aead.dev/minisign"
	"github.com/keonho-kim/meca/internal/nativeruntime"
)

func TestFetchVerifiesAndRetriesPartialDownloads(t *testing.T) {
	archive := tarball(t, archiveEntry{name: "meca", content: "complete executable"})
	var requests atomic.Int32
	client := releaseFixture(t, archive, nil, func(writer http.ResponseWriter, request *http.Request) bool {
		if request.URL.Path == "/releases/assets/2" && requests.Add(1) == 1 {
			writer.Header().Set("Content-Length", fmt.Sprint(len(archive)))
			_, _ = writer.Write(archive[:len(archive)/2])
			return true
		}
		return false
	})
	root := temporaryRoot(t)
	version, err := client.fetch(context.Background(), root, fixtureSystem(), runtime.GOARCH)
	if err != nil || version != "v0.0.20261026" || requests.Load() != 2 {
		t.Fatalf("fetch = %q, %v; download attempts %d", version, err, requests.Load())
	}
	file, err := root.Open("meca")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	body, err := io.ReadAll(file)
	if err != nil || string(body) != "complete executable" {
		t.Fatalf("extracted executable = %q, %v", body, err)
	}
	file, err = root.Open("release.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	body, err = io.ReadAll(file)
	if err != nil || !bytes.Equal(body, archive) {
		t.Fatal("retried archive was appended to the partial response")
	}
}

func TestArchiveName(t *testing.T) {
	for _, platform := range []struct{ system, architecture, suffix string }{
		{"darwin", "arm64", "macos_arm64"},
		{"linux", "arm64", "linux_arm64"}, {"linux", "amd64", "linux_amd64"},
	} {
		got, err := archiveName("v0.0.20261026", platform.system, platform.architecture)
		if err != nil || got != "meca_0.0.20261026_"+platform.suffix+".tar.gz" {
			t.Fatalf("platform archive = %q, %v", got, err)
		}
	}
	if _, err := archiveName("v0.0.20261026", "darwin", "amd64"); err == nil {
		t.Fatal("accepted unsupported Mac architecture")
	}
	for _, version := range []string{"v0.0.0-beta", "../../meca", "v0.0.20260230", "v00.0.20261026"} {
		if _, err := archiveName(version, "linux", "amd64"); err == nil {
			t.Fatalf("accepted unsupported release %q", version)
		}
	}
	if _, err := archiveName("v0.0.20261026", "windows", "amd64"); err == nil {
		t.Fatal("accepted an unsupported operating system")
	}
}

func TestArchiveChecksum(t *testing.T) {
	digest := strings.Repeat("a", 64)
	for _, manifest := range []string{"", digest + "  another.tar.gz", "xyz  meca.tar.gz", digest + "  meca.tar.gz\n" + digest + "  meca.tar.gz"} {
		if _, err := archiveChecksum(manifest, "meca.tar.gz"); err == nil {
			t.Fatalf("accepted invalid manifest %q", manifest)
		}
	}
	if got, err := archiveChecksum(strings.ToUpper(digest)+"  meca.tar.gz\n", "meca.tar.gz"); err != nil || got != digest {
		t.Fatalf("valid checksum = %q, %v", got, err)
	}
}

func TestReleaseRedirectDropsCredential(t *testing.T) {
	destination := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "" || request.Referer() != "" {
			t.Error("GitHub credentials or origin URL reached the asset host")
		}
		_, _ = writer.Write([]byte("asset"))
	}))
	defer destination.Close()
	origin := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, destination.URL+"/asset", http.StatusFound)
	}))
	defer origin.Close()
	client := &Client{http: origin.Client(), baseURL: origin.URL, token: "fixture-token"}
	client.http.CheckRedirect = releaseRedirect
	defer client.Close()
	if err := client.read(context.Background(), "/redirect", "application/octet-stream", func(reader io.Reader) error {
		_, err := io.Copy(io.Discard, reader)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseErrorsHideSignedURL(t *testing.T) {
	client := releaseFixture(t, nil, nil, func(writer http.ResponseWriter, request *http.Request) bool {
		http.Redirect(writer, request, "http://example.invalid/asset?signed-secret=private", http.StatusFound)
		return true
	})
	err := client.read(context.Background(), "/redirect", "application/octet-stream", func(io.Reader) error { return nil })
	if err == nil || strings.Contains(err.Error(), "signed-secret") || strings.Contains(err.Error(), "fixture-token") {
		t.Fatalf("release error is missing or exposes a secret: %v", err)
	}
}

// Use this package's executable as gh. A shell script on PATH would
// neither run as a native Windows program nor verify the requested host.
func TestMain(m *testing.M) {
	if os.Getenv("MECA_TEST_GH") == "fixture" {
		if strings.Join(os.Args[1:], " ") != "auth token --hostname github.com" {
			os.Exit(2)
		}
		fmt.Println("fixture-cli-token")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestCredentialSources(t *testing.T) {
	directory := t.TempDir()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(binary, filepath.Join(directory, "gh"+nativeruntime.Suffix)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MECA_TEST_GH", "fixture")
	for _, tc := range []struct{ name, primary, secondary, want string }{
		{"GH_TOKEN first", "primary", "secondary", "primary"},
		{"GITHUB_TOKEN", "", "secondary", "secondary"},
		{"CLI login", "", "", "fixture-cli-token"},
		{"anonymous", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := directory
			if tc.want == "" {
				path = t.TempDir()
			}
			t.Setenv("PATH", path)
			t.Setenv("GH_TOKEN", tc.primary)
			t.Setenv("GITHUB_TOKEN", tc.secondary)
			if got := Credential(t.Context()); got != tc.want {
				t.Fatalf("wrong credential source for %s", tc.name)
			}
		})
	}
}

func TestSignedManifestRequiredWithPinnedKey(t *testing.T) {
	public, private, err := minisign.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tamper := range []bool{false, true} {
		var signature []byte
		client := releaseFixture(t, tarball(t, archiveEntry{name: "meca", content: "executable"}), func(latest *release, manifest *string) {
			signature = minisign.Sign(private, []byte(*manifest))
			latest.Assets = append(latest.Assets, asset{ID: 3, Name: "checksums.txt.minisig", Size: int64(len(signature))})
			if tamper {
				*manifest += "\n"
			}
		}, func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path != "/releases/assets/3" {
				return false
			}
			w.Write(signature)
			return true
		})
		client.verificationKey = public.String()
		if _, err := client.fetch(t.Context(), temporaryRoot(t), fixtureSystem(), runtime.GOARCH); (err != nil) != tamper {
			t.Fatal(tamper, err)
		}
	}
}
