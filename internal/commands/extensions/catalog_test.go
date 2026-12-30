// Purpose: Check native capability filtering and prerequisite ordering before any download.
// Pattern: Cross-platform installer behavior tests.
// Usage: go test ./internal/commands/extensions.
// Related: internal/commands/extensions/catalog.go, internal/commands/startup/install.go.
package extensions

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/keonho-kim/meca/internal/tools/desktop/bundle"
	"slices"
	"testing"
)

func TestNativeChoices(t *testing.T) {
	state := Inventory(t.TempDir())
	supported := runtime.GOOS == "darwin" && runtime.GOARCH == "arm64"
	if (state.State(MacOSVM) == Missing) != supported || Valid([]string{MacOSVM}) != supported {
		t.Fatal(state)
	}
	if plan := Resolve([]string{Desktop, Browser}); !slices.Equal(plan, []string{Browser, Desktop}) {
		t.Fatal(plan)
	}
	if !supported {
		return
	}
	for _, names := range [][]string{{MacOSVM}, {MacOSVM, Desktop}, {Desktop, MacOSVM}} {
		if plan := Resolve(names); !slices.Equal(plan, []string{Desktop, MacOSVM}) {
			t.Fatal(plan)
		}
	}
	if Valid([]string{MacOSVM, MacOSVM}) {
		t.Fatal("duplicate VM selection")
	}
}

func TestExtensionInstallDoesNotActivateUntrustedHelper(t *testing.T) {
	t.Setenv("MECA_DESKTOP", "off")
	state := t.TempDir()
	manager := Manager{State: state}
	if s := Inventory(state); s.State(Desktop) != Disabled || s.State(Browser) != Missing {
		t.Fatal(s)
	}
	target := bundle.Path(state)
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("not a distribution"), 0700); err != nil {
		t.Fatal(err)
	}
	response, err := manager.Run(t.Context(), Request{Action: "install", Names: []string{Desktop}})
	if err != nil || !slices.Equal(response.Failed, []string{Desktop}) || response.State(Desktop) != Disabled {
		t.Fatal("failed installation changed preference", err)
	}
	t.Setenv("MECA_DESKTOP", "host")
	status, err := manager.Run(t.Context(), Request{Action: "status"})
	if err != nil || status.State(Desktop) != Unavailable {
		t.Fatal("invalid helper available", err)
	}
	if _, err = manager.Run(t.Context(), Request{Action: "guide"}); err == nil {
		t.Fatal("permission guide ran an unverified helper")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Install(ctx, state, []string{Browser, Desktop}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled installation continued", err)
	}
}
