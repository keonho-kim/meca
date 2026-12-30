// Purpose: Verify guest staging, fresh process selection and cleanup without a macOS VM.
// Pattern: Real bundle tools with a controlled provider subprocess.
// Usage: go test ./internal/tools/desktop on macOS.
// Related: internal/tools/desktop/environment_darwin.go, docs/desktop-tools.md.
package desktop

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func TestGuestStagesOnlyTheSelectedApplication(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0700); err != nil {
			t.Fatal(err)
		}
	}
	helper := filepath.Join(root, "guest")
	write(helper, `#!/bin/sh
set -eu
if test "$1" = launch; then
 test "$2" = --no-attach
 test "$3" = 'MECA Guest'
 test -x vm/share/meca/Project.app/Contents/MacOS/App
 touch launched
 echo '{"ok":true,"data":{"pid":12}}'
elif test "$1" = list-apps && test "$3" = com.example.App; then
 if test -e launched; then
  echo '{"ok":true,"data":{"apps":[{"pid":42,"bundle_id":"com.example.App"}]}}'
 else
  echo '{"ok":true,"data":{"apps":[]}}'
 fi
elif test "$1" = --session && test "$2" = agent; then
 case "$3" in
  list-windows) echo '{"ok":true,"data":[{"id":"selected","pid":42}]}' ;;
  screenshot) test "$#" = 5 && test "$4" = --window-id && test "$5" = selected || exit 1
   echo '{"ok":true,"data":{"format":"png","data":"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="}}' ;;
  *) exit 1 ;;
 esac
else exit 1; fi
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
	e := environment{dir: root}
	share := filepath.Join(root, "vm", "share")
	e.attachGuest(share, func(ctx context.Context, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, helper, args...)
		cmd.Dir = root
		return cmd
	})
	if err := os.MkdirAll(share, 0700); err != nil {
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
	views := &surface.Registry{}
	session := Session{id: "agent", env: &e, gate: surface.NewGate(), observer: surface.Observer{Registry: views, Workspace: "project"}}
	ctx := surface.WithConversation(t.Context(), "test")
	session.bindWindow(ctx, window{ID: "selected", PID: 42})
	if session.view == nil {
		t.Fatal("guest window not published")
	}
	defer session.view.Detach()
	frame, err := views.RoomCapture(session.view.ID)(ctx)
	if err != nil || len(frame.PNG) == 0 {
		t.Fatal("guest frame missing", err)
	}
	frame.Release()
	if err := e.close(); err != nil {
		t.Fatal(err)
	}
}
