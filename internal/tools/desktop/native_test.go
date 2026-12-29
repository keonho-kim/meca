// Purpose: Exercise isolated applications with the pinned desktop helper.
// Pattern: Opt-in native integration case.
// Usage: MECA_TEST_DESKTOP=<installed state> go test -run TestIndependentDisplays ./internal/tools/desktop
// Related: internal/tools/desktop/environment_linux.go, docs/development.md.
package desktop

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func TestIndependentDisplays(t *testing.T) {
	state := os.Getenv("MECA_TEST_DESKTOP")
	if state == "" {
		t.Skip("needs a private desktop fixture")
	}
	if state == "install" {
		state = t.TempDir()
		if _, err := Install(t.Context(), state); err != nil {
			t.Fatal(err)
		}
		t.Log("installed agent-desktop", version)
	}
	app := nativeApp(t)
	registry := &surface.Registry{}
	base := t.TempDir()
	session := func() *Session {
		return New(state, base, func(v string) string { return v }, surface.Observer{Registry: registry, Workspace: "project"})
	}
	a, b := session(), session()
	if a == nil || b == nil {
		t.Fatal("install the helper in the fixture state")
	}
	ctx := surface.WithConversation(t.Context(), "room")
	defer a.Close(ctx)
	defer b.Close(ctx)
	perform := func(t *testing.T, s *Session, ctx context.Context, r Request) Result {
		t.Helper()
		out, err := s.Run(ctx, r)
		if err != nil {
			t.Fatalf("%s: %v", r.Action, err)
		}
		return out
	}
	t.Run("workers", func(t *testing.T) {
		for name, s := range map[string]*Session{"Aria": a, "Hana": b} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				c := surface.WithName(ctx, name)
				launched := perform(t, s, c, Request{Action: "launch", Path: app})
				if runtime.GOOS == "windows" {
					actual, err := os.ReadFile(filepath.Join(s.env.dir, "application", "desktop"))
					expected := strings.TrimPrefix(s.env.desktopName, "WinSta0\\")
					if s.mode == "project" {
						expected = "Default"
					}
					if err != nil || expected == "" || !strings.EqualFold(string(actual), expected) {
						t.Fatal("unexpected desktop", string(actual), expected, err)
					}
					t.Logf("agent=%s pid=%d display=%s windows=%d", name, s.pid, actual, len(launched.Windows))
				}
				snap := func() string { return perform(t, s, c, Request{Action: "snapshot"}).Text }
				find := func(role string) string {
					for line := range strings.SplitSeq(snap(), "\n") {
						parts := strings.Fields(line)
						if len(parts) > 1 && parts[1] == role && (role != "button" || strings.Contains(line, "Save")) {
							return parts[0]
						}
					}
					t.Fatalf("no %s in test window", role)
					return ""
				}
				perform(t, s, c, Request{Action: "fill", Target: find("textfield"), Value: name})
				perform(t, s, c, Request{Action: "click", Target: find("button")})
				if got := snap(); !strings.Contains(got, "Saved "+name) {
					t.Fatal(got)
				}
				if runtime.GOOS == "windows" {
					saved, err := os.ReadFile(filepath.Join(s.env.dir, "application", "saved"))
					if err != nil || string(saved) != name {
						t.Fatal("unexpected saved value", err)
					}
					t.Logf("verified %s via UI Automation and application state", name)
				}
			})
		}
	})
	if t.Failed() {
		return
	}
	if a.pid == b.pid || a.id == b.id || a.mode == "win32" && a.env.desktopName == b.env.desktopName {
		t.Fatal("workers shared a session or application")
	}
	views := registry.List("project", "room")
	if len(views) != 2 || views[0].Name != "Aria" || views[1].Name != "Hana" {
		t.Fatal(views)
	}
	for _, v := range views {
		capture := registry.Lookup("project", "room", v.ID)
		frame, err := capture(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(frame.PNG) == 0 || !frame.Pointer {
			t.Fatalf("%s: no frame (%d bytes, pointer=%v)", v.Name, len(frame.PNG), frame.Pointer)
		}
		frame.Release()
	}
	perform(t, a, ctx, Request{Action: "close"})
	if got := perform(t, b, ctx, Request{Action: "snapshot"}); !strings.Contains(got.Text, "Saved Hana") {
		t.Fatal(got)
	}
	perform(t, b, ctx, Request{Action: "close"})
	if files, err := os.ReadDir(base); err != nil || len(files) > 0 || len(registry.List("project", "room")) > 0 {
		t.Fatal(files, err)
	}
}

func nativeApp(t *testing.T) string {
	if runtime.GOOS != "linux" {
		app := os.Getenv("MECA_TEST_DESKTOP_APP")
		if !filepath.IsAbs(app) {
			t.Fatal("requires an explicit test application")
		}
		return app
	}
	t.Setenv("MECA_DESKTOP", "xvfb")
	app := filepath.Join(t.TempDir(), "test-app")
	if err := os.WriteFile(app, []byte(`#!/usr/bin/python3
import gi
gi.require_version('Gtk','3.0')
from gi.repository import Gtk
win=Gtk.Window(title="Fixture")
win.set_default_size(350,160)
box=Gtk.Box(orientation=Gtk.Orientation.VERTICAL)
win.add(box)
entry=Gtk.Entry()
btn=Gtk.Button(label="Save")
label=Gtk.Label(label="Ready")
for w in [entry,btn,label]: box.pack_start(w,True,True,0)
btn.connect('clicked',lambda b:label.set_text("Saved "+entry.get_text()))
win.show_all()
Gtk.main()
`), 0700); err != nil {
		t.Fatal(err)
	}
	return app
}
