//go:build !windows

// Purpose: Verify release publication, draft recovery and preflight failures.
// Pattern: Offline publication adapter tests.
// Usage: go test ./scripts/release -run TestPublish.
// Related: scripts/release/publish.sh, scripts/release/prepare_test.go, .github/workflows/release.yml.
package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublishRelease(t *testing.T) {
	for _, mode := range []string{"existing", "new", "extra build tags", "stale", "changed tag", "bad checksum", "missing notice", "missing UI notice", "conflicting tags", "wrong platform", "CGO enabled", "missing build tag", "lookalike build tag", "wrong variant tag", "desktop variant", "unreadable build metadata", "immutable", "auth failure", "lease failure", "upload failure", "signed", "partial retry", "unchanged", "digest mismatch"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			copyReleaseScript(t, root, "publish.sh")
			writeReleaseFile(t, root, "docs/release-notes.md", "Fixture notes\n")
			var manifest strings.Builder
			for _, platform := range []string{"linux_amd64", "linux_arm64", "macos_arm64"} {
				name := "meca_0.0.20261026_" + platform + ".tar.gz"
				body := releaseArchive(t, mode != "missing notice", mode != "missing UI notice", releaseMetadata(platform, mode))
				writeReleaseFile(t, root, "dist/"+name, string(body))
				fmt.Fprintf(&manifest, "%x  %s\n", sha256.Sum256(body), name)
			}
			writeReleaseFile(t, root, "dist/checksums.txt", manifest.String())
			if mode == "bad checksum" {
				writeReleaseFile(t, root, "dist/meca_0.0.20261026_linux_amd64.tar.gz", "corrupted")
			}
			if mode == "partial retry" || mode == "unchanged" {
				var prior strings.Builder
				for i, line := range strings.Split(strings.TrimSpace(manifest.String()), "\n") {
					parts := strings.Fields(line)
					if i == 1 && mode == "partial retry" {
						continue
					}
					fmt.Fprintf(&prior, "%s\tsha256:%s\n", parts[1], parts[0])
				}
				if mode == "unchanged" {
					fmt.Fprintf(&prior, "checksums.txt\tsha256:%x\n", sha256.Sum256([]byte(manifest.String())))
				}
				writeReleaseFile(t, root, "prior", prior.String())
			}
			writeReleaseFile(t, root, "commands/git", fakeReleaseGit)
			writeReleaseFile(t, root, "commands/gh", fakeReleaseGitHub)
			writeReleaseFile(t, root, "commands/go", fakeReleaseGo)
			commit, previous := strings.Repeat("1", 40), strings.Repeat("2", 40)
			main, remote := commit, previous
			if mode == "new" {
				previous, remote = "", ""
			}
			if mode == "stale" {
				main = strings.Repeat("3", 40)
			}
			if mode == "changed tag" {
				remote = strings.Repeat("4", 40)
			}
			key := ""
			if mode == "signed" {
				key = "fixture-public"
			}
			command := exec.Command("bash", "publish.sh")
			command.Dir = root
			command.Env = append(os.Environ(),
				"PATH="+filepath.Join(root, "commands")+string(os.PathListSeparator)+os.Getenv("PATH"),
				"MECA_RELEASE_PUBLIC_KEY="+key, "MECA_RELEASE_PRIVATE_KEY=", "MECA_RELEASE_PASSWORD=",
				"GITHUB_REPOSITORY=example/meca", "GITHUB_SHA="+commit, "GH_TOKEN=fixture-token",
				"GITHUB_STEP_SUMMARY="+filepath.Join(root, "output"), "MECA_RELEASE_TAG=v0.0.20261026", "MECA_PREVIOUS_TAG="+previous,
				"RELEASE_TEST_COMMIT="+commit, "RELEASE_TEST_MAIN="+main, "RELEASE_TEST_TAG="+remote,
				"RELEASE_TEST_MODE="+mode, "RELEASE_TEST_CALLS="+filepath.Join(root, "calls"))
			command.Env = append(command.Env, "RELEASE_TEST_METADATA="+filepath.Join(root, "metadata-calls"))
			output, err := command.CombinedOutput()
			remaining, globErr := filepath.Glob(filepath.Join(root, ".cache/release-verify.*"))
			if globErr != nil || len(remaining) != 0 {
				t.Fatalf("release verification files remain: %v, %v", remaining, globErr)
			}
			calls, _ := os.ReadFile(filepath.Join(root, "calls"))
			summary, _ := os.ReadFile(filepath.Join(root, "output"))
			success := mode == "existing" || mode == "new" || mode == "extra build tags" || mode == "signed" || mode == "partial retry" || mode == "unchanged"
			if success {
				metadataCalls, readErr := os.ReadFile(filepath.Join(root, "metadata-calls"))
				if readErr != nil || strings.Count(string(metadataCalls), "\n") != 3 {
					t.Fatal("archives were not verified exactly once", string(metadataCalls), readErr)
				}
				if err != nil || !bytes.Contains(summary, []byte("/example/meca/releases/tag/v0.0.20261026")) || !strings.Contains(string(calls), "push --force-with-lease=refs/tags/v0.0.20261026:"+previous) {
					t.Fatalf("publish: %v\n%s\n%s", err, output, calls)
				}
				create := strings.Index(string(calls), "release create")
				if mode == "new" {
					if create < 0 || create >= strings.Index(string(calls), "release upload") {
						t.Fatal("new release was not staged before uploading")
					}
				} else if create >= 0 {
					t.Fatal("existing release was not reused", string(calls))
				}
				upload := strings.Index(string(calls), "release upload")
				edit := strings.Index(string(calls), "release edit")
				if mode == "unchanged" {
					if upload >= 0 || edit < 0 {
						t.Fatal("identical assets must be reused", string(calls))
					}
					return
				}
				if (mode == "signed") != strings.Contains(string(calls), "dist/checksums.txt.minisig") {
					t.Fatal("signature did not match the selected signing policy")
				}
				checksums := strings.Index(string(calls), "dist/checksums.txt")
				if upload < 0 || checksums < upload || edit < checksums || strings.Count(string(calls), "release upload") != 2 {
					t.Fatal("expected payloads then manifest before publishing", string(calls))
				}
				if mode == "partial retry" && (!strings.Contains(string(calls), "linux_arm64.tar.gz") || strings.Count(string(calls), ".tar.gz") != 1) {
					t.Fatal("only the missing archive should be uploaded", string(calls))
				}
				return
			}
			if mode == "stale" {
				if err != nil || len(summary) != 0 || len(calls) != 0 {
					t.Fatal("stale commit performed publication work")
				}
				return
			}
			if err == nil || len(summary) != 0 || strings.Contains(string(calls), "release edit") {
				t.Fatalf("failed publication reported success: %v\n%s\n%s", err, output, calls)
			}
			if mode == "upload failure" && strings.Contains(string(calls), "dist/checksums.txt") {
				t.Fatal("manifest advanced after a failed archive upload")
			}
			if mode != "lease failure" && mode != "upload failure" && mode != "digest mismatch" && (strings.Contains(string(calls), "push ") || strings.Contains(string(calls), "release upload")) {
				t.Fatal("preflight failure moved the remote tag or uploaded assets")
			}
			if mode == "lease failure" && strings.Contains(string(calls), "release upload") {
				t.Fatal("conflicting tag update still uploaded assets")
			}
		})
	}
}

func releaseArchive(t *testing.T, notice, uiNotice bool, metadata string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(gz)
	for _, name := range []string{"meca", "LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md", "WORKERD_LICENSE", "TYPESCRIPT_LICENSE", "TYPESCRIPT_NOTICE.txt", "WEBUI_THIRD_PARTY_NOTICES.txt"} {
		if name == "NOTICE" && !notice || name == "WEBUI_THIRD_PARTY_NOTICES.txt" && !uiNotice {
			continue
		}
		body := []byte("fixture " + name)
		if name == "meca" {
			body = []byte(metadata)
		}
		if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

const fakeReleaseGit = `#!/bin/sh
if [ "$1" = -c ]; then shift 2; fi
case "$1" in
  rev-parse) echo "$RELEASE_TEST_COMMIT" ;;
  ls-remote)
    printf '%s\trefs/heads/main\n' "$RELEASE_TEST_MAIN"
    if [ -n "$RELEASE_TEST_TAG" ]; then printf '%s\trefs/tags/v0.0.20261026\n' "$RELEASE_TEST_TAG"; fi ;;
  push)
    printf '%s\n' "$*" >> "$RELEASE_TEST_CALLS"
    if [ "$RELEASE_TEST_MODE" = 'lease failure' ]; then exit 1; fi ;;
  *) exit 2 ;;
esac
`

const fakeReleaseGitHub = `#!/bin/sh
set -eu
if [ "$1 $2" = 'release view' ]; then
  case "$RELEASE_TEST_MODE" in
    new) if [ ! -e created ];then echo 'release not found' >&2; exit 1;fi ;;
    'auth failure') echo 'gh: Unauthorized (HTTP 401)' >&2; exit 1 ;;
    immutable) echo true; exit ;;
  esac
  echo false
  if [ -e prior ];then cat prior;fi
  if [ -e uploaded ] && [ "$RELEASE_TEST_MODE" != "digest mismatch" ];then cat uploaded;fi
  exit
fi
printf '%s\n' "$*" >> "$RELEASE_TEST_CALLS"
case "$2" in
  create) touch created ;;
  upload)
    if [ "$RELEASE_TEST_MODE" = 'upload failure' ]; then exit 1;fi
    shift 3
    for file in "$@"; do
      case "$file" in
        dist/*)
          if command -v sha256sum >/dev/null;then hash=$(sha256sum "$file");else hash=$(shasum -a 256 "$file");fi
          printf '%s\tsha256:%s\n' "${file##*/}" "${hash%% *}" >> uploaded ;;
      esac
    done ;;
  edit) ;;
  *) exit 2 ;;
esac
`

const fakeReleaseGo = `#!/bin/sh
if [ "$*" = "-C devtools run ./cmd/signrelease" ] && [ "$MECA_RELEASE_PUBLIC_KEY" = fixture-public ]; then
  echo fixture >dist/checksums.txt.minisig
  exit
fi
[ "$1" = version ] && [ "$2" = -m ] && [ "$#" = 3 ] || exit 2
printf '%s\n' "$3" >> "$RELEASE_TEST_METADATA"
if grep -Fq 'invalid executable' "$3"; then
  echo 'fixture: unreadable Go build metadata' >&2
  exit 1
fi
cat "$3"
`
