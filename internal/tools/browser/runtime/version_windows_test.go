// Purpose: Ensure Windows checks PE metadata instead of executing an unverified helper.
// Pattern: Build-selected platform adapter.
// Usage: Exercise native archive selection and rejection of a fake executable.
// Related: internal/tools/browser/runtime/version_windows.go.
package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsBrowserAssets(t *testing.T) {
	const version = "157.0.8103.78"
	for _, arch := range []string{"amd64", "arm64"} {
		chrome, err := chromeAsset("windows", arch, version)
		if err != nil || !strings.HasSuffix(chrome.url, "/win64/chrome-win64.zip") || chrome.executable != "chrome-win64/chrome.exe" {
			t.Fatal(chrome, err)
		}
		agent, err := agentAsset("windows", arch, false)
		if err != nil || filepath.Ext(agent.executable) != ".exe" || len(agent.digest) != 64 {
			t.Fatal(agent, err)
		}
	}
	path := filepath.Join(t.TempDir(), "chrome.exe")
	if err := os.WriteFile(path, []byte("Chrome "+version), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyChrome(t.Context(), path, version); err == nil {
		t.Fatal("accepted plain version text as a browser executable")
	}
}
