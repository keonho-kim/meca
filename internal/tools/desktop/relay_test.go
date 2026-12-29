//go:build linux || windows

// Purpose: Exercise the installed Windows worker both on native pipes and across WSL.
// Pattern: Reuse the same application scenario, including frame delivery and teardown.
// Usage: The hosted runner sets MECA_TEST_DESKTOP_RELAY to its temporary Windows install.
// Related: internal/tools/desktop/worker.go, scripts/test/windows.ps1.
package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func TestWindowsDisplayWorker(t *testing.T) {
	runner := os.Getenv("MECA_TEST_DESKTOP_RELAY")
	if runner == "" {
		t.Skip("requires an installed Windows fixture")
	}
	app := os.Getenv("MECA_TEST_DESKTOP_APP")
	if !filepath.IsAbs(runner) || !filepath.IsAbs(app) {
		t.Fatal("expected absolute worker and application paths")
	}
	t.Setenv("MECA_DESKTOP", "wsl:"+runner)
	verifyDisplays(t, app, func(observer surface.Observer) Client {
		redact := func(s string) string { return s }
		if runtime.GOOS == "windows" {
			return &relay{runner: runner, observer: observer, redact: redact}
		}
		client := Bind("", "", redact, observer)
		if client == nil {
			t.Fatal("WSL could not discover the Windows worker")
		}
		return client
	})
}
