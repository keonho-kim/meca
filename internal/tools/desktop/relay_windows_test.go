// Purpose: Run the production Windows side of the WSL bridge in a native desktop session.
// Pattern: The same two-worker scenario over child pipes and the installed CLI.
// Usage: The disposable Windows install suite sets MECA_TEST_DESKTOP_RELAY.
// Related: internal/tools/desktop/worker.go, scripts/test/windows.ps1.
package desktop

import (
	"os"
	"testing"

	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func TestWindowsDisplayWorker(t *testing.T) {
	runner := os.Getenv("MECA_TEST_DESKTOP_RELAY")
	if runner == "" {
		t.Skip("requires an installed Windows fixture")
	}
	verifyDisplays(t, nativeApp(t), func(observer surface.Observer) Client {
		return &relay{runner: runner, observer: observer, redact: func(s string) string { return s }}
	})
}
