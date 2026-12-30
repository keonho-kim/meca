// Purpose: Exercise workflow ownership and fail-closed activation without a real display.
// Pattern: Local filesystem contract with independent executors.
// Usage: go test ./internal/tools/desktop
// Related: internal/tools/desktop/session.go, internal/tools/desktop/windows.go.
package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/tools/desktop/bundle"
)

func TestApplicationLeaseSurvivesBetweenActions(t *testing.T) {
	state := t.TempDir()
	if err := os.Mkdir(filepath.Join(state, "desktop-runtime"), 0700); err != nil {
		t.Fatal(err)
	}
	first := Session{state: state, mode: "host", env: &environment{dir: t.TempDir()}}
	second := Session{state: state, mode: "host", env: &environment{dir: t.TempDir()}}
	defer first.closeLocked()
	defer second.closeLocked()
	target := window{PID: os.Getpid()}
	for _, tc := range []struct {
		client *Session
		ok     bool
	}{{&first, true}, {&second, false}, {&first, true}} {
		if got, err := tc.client.claim(target); err != nil || got != tc.ok {
			t.Fatal(got, err)
		}
	}
	if err := first.closeLocked(); err != nil {
		t.Fatal(err)
	}
	if got, err := second.claim(target); err != nil || !got {
		t.Fatal(got, err)
	}
}

func TestInvalidInstallationNeverStartsADisplay(t *testing.T) {
	t.Setenv("MECA_DESKTOP", "project")
	state, dir := t.TempDir(), t.TempDir()
	if client := New(state, dir, nil, surface.Observer{}); client != nil {
		t.Fatal("missing helper advertised")
	}
	if err := os.MkdirAll(filepath.Dir(bundle.Path(state)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundle.Path(state), []byte("bad"), 0700); err != nil {
		t.Fatal(err)
	}
	s := New(state, dir, nil, surface.Observer{})
	if s == nil {
		t.Skip("not a desktop build target")
	}
	if _, err := s.Run(t.Context(), Request{Action: "launch", Path: "unknown"}); err == nil || s.env != nil {
		t.Fatal("unverified helper admitted")
	}
	t.Setenv("MECA_DESKTOP", "off")
	if New(state, dir, nil, surface.Observer{}) != nil {
		t.Fatal("disabled tool advertised")
	}
}
