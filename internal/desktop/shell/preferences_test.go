//go:build desktop

// Purpose: Verify window preferences survive restarts and disconnected screens.
// Pattern: Desktop behavior test without a running window system.
// Usage: go test -tags desktop ./internal/desktop/shell
// Related: internal/desktop/shell/preferences.go.
package shell

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestRestoreDesktop(t *testing.T) {
	dir := t.TempDir()
	var first, second preferences
	first.state, second.state = dir, dir
	first.load()
	b := application.Rect{X: -890, Y: 24, Width: 840, Height: 710}
	first.saveBounds(b)
	if err := first.setTheme("dark"); err != nil {
		t.Fatal(err)
	}
	first.setNotifications(true)
	firstApp := &Shell{}
	firstApp.prefs.state = dir
	firstApp.prefs.load()
	if offer, err := firstApp.ClaimExtensionOffer(); err != nil || !offer {
		t.Fatal("first offer", offer, err)
	}
	reopened := &Shell{}
	reopened.prefs.state = dir
	reopened.prefs.load()
	if offer, err := reopened.ClaimExtensionOffer(); err != nil || offer {
		t.Fatal("offer repeated", offer, err)
	}
	if !second.load() || second.Bounds != b || second.theme() != "dark" {
		t.Fatal("window preferences lost")
	}
	main := &application.Screen{Bounds: application.Rect{Width: 1200, Height: 900}}
	left := &application.Screen{Bounds: application.Rect{X: -1200, Width: 1200, Height: 900}}
	if visible(b, []*application.Screen{main}) || !visible(b, []*application.Screen{main, left}) {
		t.Fatal("disconnected screen not detected")
	}
}
