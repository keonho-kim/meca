//go:build !windows

// Purpose: Keep a failed cross-build from replacing any previously packaged archive.
// Pattern: Offline release failure regression.
// Usage: go test ./scripts/release.
// Related: scripts/release/build.sh, scripts/release/prepare_test.go.
package release

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBuildFailureKeepsPreviousRelease(t *testing.T) {
	root := t.TempDir()
	copyReleaseScript(t, root, "build.sh")
	for _, path := range []string{
		"LICENSE", "NOTICE", "docs/THIRD_PARTY_NOTICES.md", "webui/dist/THIRD_PARTY_NOTICES.txt",
		"internal/tools/codemode/workerd/LICENSE", "internal/tools/codemode/tscompiler/LICENSE",
		"internal/tools/codemode/tscompiler/NOTICE.txt",
	} {
		writeReleaseFile(t, root, path, "notice")
	}
	writeReleaseFile(t, root, "commands/go", `#!/bin/sh
if [ "$GOOS/$GOARCH" = linux/arm64 ]; then echo 'target unavailable' >&2; exit 1; fi
while [ "$#" -gt 1 ]; do
    if [ "$1" = -o ]; then echo binary > "$2"; exit; fi
    shift
done
exit 2
`)
	const archive = "dist/meca_0.0.20261026_linux_amd64.tar.gz"
	const manifest = "dist/checksums.txt"
	writeReleaseFile(t, root, archive, "previous")
	writeReleaseFile(t, root, manifest, "previous")
	command := exec.Command("bash", "build.sh", "v0.0.20261026")
	command.Dir = root
	command.Env = append(os.Environ(), "PATH="+filepath.Join(root, "commands")+string(os.PathListSeparator)+os.Getenv("PATH"))
	if output, err := command.CombinedOutput(); err == nil || !bytes.Contains(output, []byte("target unavailable")) {
		t.Fatalf("expected target failure: %v\n%s", err, output)
	}
	for _, path := range []string{archive, manifest} {
		if data, err := os.ReadFile(filepath.Join(root, path)); err != nil || string(data) != "previous" {
			t.Fatalf("failed build replaced %s: %v", path, err)
		}
	}
	if files, err := os.ReadDir(filepath.Join(root, "dist")); err != nil || len(files) != 2 {
		t.Fatalf("unexpected release files: %v, %v", files, err)
	}
}
