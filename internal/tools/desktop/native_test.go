// Purpose: Exercise isolated applications with the pinned desktop helper.
// Pattern: Opt-in native integration case.
// Usage: MECA_TEST_DESKTOP=<installed state> go test -run TestIndependentDisplays ./internal/tools/desktop
// Related: internal/tools/desktop/environment_linux.go, docs/development.md.
package desktop

import (
	"bytes"
	"context"
	"image/png"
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
	base := t.TempDir()
	newSession := func(observer surface.Observer) Client {
		s := New(state, base, func(v string) string { return v }, observer)
		if s == nil {
			t.Fatal("install the helper in the fixture state")
		}
		if runtime.GOOS == "windows" && os.Getenv("MECA_DESKTOP") == "" && s.mode != "win32" {
			t.Fatal("private desktops must be the Windows default")
		}
		return s
	}
	verifyDisplays(t, app, newSession)
	if files, err := os.ReadDir(base); err != nil || len(files) > 0 {
		t.Fatal(files, err)
	}
}

func verifyDisplays(t *testing.T, app string, create func(surface.Observer) Client) {
	t.Helper()
	registry := &surface.Registry{}
	observer := surface.Observer{Registry: registry, Workspace: "project"}
	a, b := create(observer), create(observer)
	for _, phase := range []string{"open", "reopen"} {
		if !t.Run(phase, func(t *testing.T) {
			exerciseDisplays(t, registry, a, b, app)
		}) {
			return
		}
	}
}

func exerciseDisplays(t *testing.T, registry *surface.Registry, a, b Client, app string) {
	t.Helper()
	ctx := surface.WithConversation(t.Context(), "room")
	defer a.Close(ctx)
	defer b.Close(ctx)
	perform := func(t *testing.T, s Client, ctx context.Context, r Request) Result {
		t.Helper()
		out, err := s.Run(ctx, r)
		if err != nil {
			t.Fatalf("%s: %v", r.Action, err)
		}
		return out
	}
	t.Run("workers", func(t *testing.T) {
		for name, s := range map[string]Client{"Aria": a, "Hana": b} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				c := surface.WithName(ctx, name)
				launched := perform(t, s, c, Request{Action: "launch", Path: app})
				if len(launched.Windows) != 1 {
					t.Fatalf("expected one app window, got %d", len(launched.Windows))
				}
				if s, native := s.(*Session); native && runtime.GOOS == "windows" {
					actual, err := os.ReadFile(filepath.Join(s.env.dir, "application", "desktop"))
					expected := strings.TrimPrefix(s.env.desktopName, "WinSta0\\")
					if s.mode == "project" {
						expected = "Default"
					}
					if err != nil || expected == "" || !strings.EqualFold(string(actual), expected) {
						t.Fatal("unexpected desktop", string(actual), expected, err)
					}
					t.Logf("agent=%s pid=%d display=%s windows=%d", name, s.env.pid, actual, len(launched.Windows))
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
				if s, native := s.(*Session); native && runtime.GOOS == "windows" {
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
	if first, native := a.(*Session); native {
		second := b.(*Session)
		if first.env.pid == second.env.pid || first.id == second.id || first.mode == "win32" && first.env.desktopName == second.env.desktopName {
			t.Fatal("workers shared a session or application")
		}
		for ref := range first.positions {
			if _, err := second.Run(ctx, Request{Action: "click", Target: ref}); err == nil {
				t.Fatal("accepted a foreign snapshot ref")
			}
			break
		}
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
		pic, decode := png.Decode(bytes.NewReader(frame.PNG))
		frame.Release()
		if decode != nil || !frame.Pointer {
			t.Fatalf("%s: invalid display capture (%v, pointer=%v)", v.Name, decode, frame.Pointer)
		}
		area := pic.Bounds()
		origin := pic.At(0, 0)
		visible := false
		for y := 0; y < area.Dy() && !visible; y++ {
			for x := 0; x < area.Dx(); x++ {
				if pic.At(x, y) != origin {
					visible = true
					break
				}
			}
		}
		if !visible {
			t.Fatalf("%s: captured a blank window", v.Name)
		}
		t.Logf("%s: live pixels %dx%d, cursor %.0f,%.0f", v.Name, area.Dx(), area.Dy(), frame.X, frame.Y)
	}
	interrupted, cancel := context.WithCancel(ctx)
	cancel()
	if err := a.Close(interrupted); err != nil {
		t.Fatal(err)
	}
	if registry.Lookup("project", "room", views[0].ID) != nil {
		t.Fatal("cancelled view remained accessible")
	}
	if got := perform(t, b, ctx, Request{Action: "snapshot"}); !strings.Contains(got.Text, "Saved Hana") {
		t.Fatal(got)
	}
	perform(t, b, ctx, Request{Action: "close"})
	if len(registry.List("project", "room")) > 0 {
		t.Fatal("view survived close")
	}
	t.Log("independent windows, frame delivery, cancellation and survivor verified")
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
