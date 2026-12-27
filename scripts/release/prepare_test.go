// Purpose: Verify explicit major/minor parsing, Korean release dates and local-only tag preparation.
// Pattern: Offline shell boundary tests.
// Usage: go test ./scripts/release -run TestPrepare.
// Related: scripts/release/prepare.sh, .release-version, scripts/release/publish_test.go.
package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareDailyRelease(t *testing.T) {
	root := t.TempDir()
	copyReleaseScript(t, root, "prepare.sh")
	writeReleaseFile(t, root, "commands/date", "#!/bin/sh\n[ \"$TZ\" = Asia/Seoul ] || exit 1\necho 20261026\n")
	git := func(args ...string) string {
		t.Helper()
		command := exec.Command("git", args...)
		command.Dir = root
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git: %v\n%s", err, output)
		}
		return strings.TrimSpace(string(output))
	}
	git("init", "-q")
	git("config", "user.name", "Release fixture")
	git("config", "user.email", "release@example.invalid")
	git("commit", "--allow-empty", "-qm", "fixture")

	prepare := func(series string) (string, error) {
		t.Helper()
		writeReleaseFile(t, root, ".release-version", series+"\n")
		command := exec.Command("bash", "prepare.sh")
		command.Dir = root
		command.Env = append(os.Environ(), "PATH="+filepath.Join(root, "commands")+string(os.PathListSeparator)+os.Getenv("PATH"))
		output, err := command.CombinedOutput()
		return string(output), err
	}

	for _, series := range []string{"", "0", "0.01", "0.0.20261026", "0.0\ninjected=true"} {
		if _, err := prepare(series); err == nil {
			t.Fatalf("accepted invalid series %q", series)
		}
	}
	if git("tag", "--list") != "" {
		t.Fatal("invalid release inputs must fail before creating a tag")
	}

	const tag = "v2.5.20261026"
	check := func(previous string) {
		t.Helper()
		output, err := prepare("2.5")
		want := "tag=" + tag + "\nprevious=" + previous + "\n"
		if err != nil || output != want || git("rev-parse", tag) != git("rev-parse", "HEAD") {
			t.Fatalf("prepare: %v\n%s", err, output)
		}
	}
	check("")
	previous := git("rev-parse", "HEAD")
	git("commit", "--allow-empty", "-qm", "same day")
	check(previous)
}

func copyReleaseScript(t *testing.T, root, name string) {
	t.Helper()
	body, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	writeReleaseFile(t, root, name, string(body))
	if name == "publish.sh" {
		copyReleaseScript(t, root, "artifacts.sh")
	}
}

func writeReleaseFile(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
}
