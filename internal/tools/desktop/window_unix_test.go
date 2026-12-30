//go:build darwin || linux

// Purpose: Bind controls to an observed window without operating the host desktop.
// Pattern: Session end-to-end test with an isolated local helper protocol.
// Usage: Run go test ./internal/tools/desktop.
// Related: internal/tools/desktop/session.go, internal/tools/desktop/windows.go.
package desktop

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func TestWindowObservationAndControl(t *testing.T) {
	dir, state := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(state, "desktop-runtime"), 0700); err != nil {
		t.Fatal(err)
	}
	save := func(file, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("OPENAI_API_KEY", "fixture-not-for-desktop")
	save("app", `#!/bin/sh
set -e
test -z "$OPENAI_API_KEY"
printf '%s' "$$" > "$MECA_SCRATCH/pid.tmp"
mv "$MECA_SCRATCH/pid.tmp" "$MECA_SCRATCH/pid"
exec /bin/sleep 60
`)
	save("helper", `#!/bin/sh
set -eu
if [ "$1" = session ]; then echo '{"ok":true}'; exit; fi
case "$3" in
 list-windows|snapshot)
  if ! test -s application/pid; then echo '{"ok":true,"data":[]}'; exit; fi
  if [ "$3" = list-windows ] && [ -f pending ]; then
    mv pending seen
    echo '{"ok":false,"error":{"code":"ACTION_NOT_SUPPORTED","details":{"kind":"native_window_unproven"}}}'
    exit 1
  fi
  sed "s/APP_PID/$(cat application/pid)/g" "$3";;
 set-value) test "$5" = --stdin; cat > input; echo '{"ok":true}';;
 screenshot) cp sample.png "$4"; echo '{"ok":true}';;
 click|scroll) echo "$3 $4" >> actions; echo '{"ok":true}';;
 *) exit 1;;
esac
`)
	const win = `{"id":"view","pid":APP_PID,"process_instance":"one","app_name":"demo","title":"test token","bounds":{"width":20,"height":20}}`
	const list = `{"ok":true,"data":[` + win + `,{"id":"hidden","pid":APP_PID,"minimized":true},{"id":"other","pid":2147483647}]}`
	const snap = `{"ok":true,"data":{"window":` + win + `,"tree":{"role":"Window","children":[{"role":"Text","ref_id":"@field","name":"account","value":"token","bounds":{"width":10,"height":10}}]},"complete":true}}`
	save("pending", "")
	save("list-windows", list)
	save("snapshot", snap)
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatal(err)
	}
	save("sample.png", img.String())
	s := &Session{state: state, mode: "project", id: "demo", gate: surface.NewGate(), redact: func(v string) string { return strings.ReplaceAll(v, "token", "[redacted]") }, env: &environment{dir: dir, mode: "host", helper: filepath.Join(dir, "helper")}}
	defer s.closeLocked()
	if err := s.env.init(t.Context()); err != nil {
		t.Fatal(err)
	}
	run := func(q Request) Result {
		t.Helper()
		v, err := s.Run(t.Context(), q)
		if err != nil || v.Busy || !v.Untrusted {
			t.Fatalf("action %s: %v", q.Action, err)
		}
		return v
	}
	app := filepath.Join(dir, "app")
	launch := Request{Action: "launch", Path: app, Recheck: func(context.Context) (string, error) { return app, nil }}
	if v := run(launch); len(v.Windows) != 1 {
		t.Fatal("private application was not ready")
	}
	if _, err := s.Run(t.Context(), launch); err == nil {
		t.Fatal("second launch replaced the owned process")
	}
	if v := run(Request{Action: "windows"}); len(v.Windows) != 1 || v.Windows[0].Title != "test [redacted]" {
		t.Fatal("unrelated or unmasked window")
	}
	if v := run(Request{Action: "snapshot"}); v.Window != "view" || !strings.Contains(v.Text, "@field") || strings.Contains(v.Text, "token") {
		t.Fatal("unexpected tree")
	}
	save("pending", "")
	if _, err := s.Run(t.Context(), Request{Action: "windows"}); err == nil {
		t.Fatal("an explicit listing masked an unconfirmed window")
	}
	run(Request{Action: "fill", Target: "@field", Value: "-input\n한글"})
	if data, err := os.ReadFile(filepath.Join(dir, "input")); err != nil || string(data) != "-input\n한글" {
		t.Fatal("fill lost text", err)
	}
	click := Request{Action: "click", Target: "@field"}
	run(click)
	run(Request{Action: "scroll", Target: "@field", Direction: "down"})
	frame, err := s.captureView(t.Context(), s.view)
	if err != nil || len(frame.PNG) == 0 || !frame.Pointer {
		t.Fatal("missing live preview", err)
	}
	frame.Release()
	save("list-windows", strings.Replace(list, `"one"`, `"next"`, 1))
	if _, err := s.Run(t.Context(), click); err == nil {
		t.Fatal("different window instance accepted")
	}
	save("list-windows", list)
	if _, err := s.Run(t.Context(), click); err == nil {
		t.Fatal("an old control became valid without a new snapshot")
	}
	save("snapshot", strings.Replace(snap, `"children":[`, `"children":[{"ref_id":"@field"},`, 1))
	if _, err := s.Run(t.Context(), Request{Action: "snapshot"}); err == nil {
		t.Fatal("ambiguous target accepted")
	}
	save("snapshot", snap)
	run(Request{Action: "snapshot"})
	if _, err := s.Run(t.Context(), Request{Action: "snapshot", Target: "missing"}); err == nil {
		t.Fatal("missing target accepted")
	}
	if _, err := s.Run(t.Context(), click); err == nil {
		t.Fatal("failed refresh reused stale control")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "actions")); err != nil || string(data) != "click @field\nscroll @field\n" {
		t.Fatal("unexpected effect", err)
	}
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("private capture directory survived close")
	}
}
