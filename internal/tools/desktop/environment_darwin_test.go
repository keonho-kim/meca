// Purpose: Verify guest staging, fresh process selection and cleanup without a macOS VM.
// Pattern: Real bundle tools with a controlled provider subprocess.
// Usage: go test ./internal/tools/desktop on macOS.
// Related: internal/tools/desktop/environment_darwin.go, docs/desktop-tools.md.
package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGuestStagesOnlyTheSelectedApplication(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENT_DESKTOP_HOME", root)
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0700); err != nil {
			t.Fatal(err)
		}
	}
	helper := filepath.Join(root, "helper")
	write(helper, `#!/bin/sh
set -eu
test "$1" = sandbox
clone="$AGENT_DESKTOP_HOME/sandboxes/$3"
case "$3" in meca-*) ;; *) exit 1 ;; esac
case "$2" in
  create) mkdir -p "$clone/vm/share"; state=stopped ;;
  start) state=running ;;
  stop) touch "$clone/stopped"; state=stopped ;;
  rm) test -f "$clone/stopped"; touch "$clone/removed"; state=stopped ;;
  exec)
    test "$4" = --
    if test "$5" = launch; then
      test "$6" = --no-attach
      test "$7" = 'MECA Guest'
      test -x "$clone/vm/share/meca/Project.app/Contents/MacOS/App"
      touch "$clone/launched"
      echo '{"ok":true,"data":{"pid":12}}'
    elif test "$5" = list-apps && test "$7" = com.example.App; then
      if test -e "$clone/launched"; then
        echo '{"ok":true,"data":{"apps":[{"pid":42,"bundle_id":"com.example.App"}]}}'
      else
        echo '{"ok":true,"data":{"apps":[]}}'
      fi
    else exit 1; fi
    exit 0 ;;
  *) exit 1 ;;
esac
printf '{"ok":true,"data":{"state":"%s"}}\n' "$state"
`)
	bundle := filepath.Join(root, "A project.app")
	mac := filepath.Join(bundle, "Contents", "MacOS")
	if err := os.MkdirAll(mac, 0700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(bundle, "Contents", "Info.plist"), `<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>App</string>
<key>CFBundleIdentifier</key><string>com.example.App</string></dict></plist>`)
	app := filepath.Join(mac, "App")
	if err := os.Symlink(helper, app); err != nil {
		t.Fatal(err)
	}
	e := environment{dir: t.TempDir(), helper: helper, mode: "macos:base"}
	if err := e.init(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := e.launch(t.Context(), bundle); err == nil {
		t.Fatal("accepted an executable outside the bundle")
	}
	if err := os.Remove(app); err != nil {
		t.Fatal(err)
	}
	write(app, "#!/bin/sh\nexit 0\n")
	if err := e.launch(t.Context(), bundle); err != nil || e.pid != 42 {
		t.Fatal("failed to bind the guest app", e.pid, err)
	}
	if err := e.close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "sandboxes", e.guest, "removed")); err != nil {
		t.Fatal("guest was not retired", err)
	}
}
