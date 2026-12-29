// Purpose: Check a real private Chromium pipe without a remote debugging port.
// Pattern: Build-selected platform adapter.
// Usage: Use the test browser installed in an isolated Windows runner.
// Related: internal/tools/browser/chromium/process_windows.go.
package chromium

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestWindowsChromium(t *testing.T) {
	path := os.Getenv("MECA_BROWSER_EXECUTABLE")
	if path == "" {
		t.Skip("requires disposable Chromium")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	browser, closeBrowser, err := start(ctx, path, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := closeBrowser(); err != nil {
			t.Error(err)
		}
	}()
	var version struct{ Product string }
	if err = browser.call("", "Browser.getVersion", nil, &version, nil); err != nil || version.Product == "" {
		t.Fatal("CDP version", err)
	}
}
