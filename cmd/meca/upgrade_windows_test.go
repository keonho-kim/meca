// Purpose: Keep source-only Windows installations out of the release downloader.
// Pattern: Native entry-point test with an empty disposable home.
// Usage: Windows exercises source install and reinstall in the native workflow.
// Related: cmd/meca/upgrade.go, scripts/test/windows.ps1.
package main

import (
	"os"
	"testing"

	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

func TestWindowsSourceUpgrade(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", home)
	if err := upgradeCurrent(t.Context(), home, 0); err == nil || err.Error() != catalog.Text(catalog.UpgradeWindowsSource) {
		t.Fatal("expected source-only upgrade guidance", err)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatal("upgrade modified the profile", err)
	}
}
