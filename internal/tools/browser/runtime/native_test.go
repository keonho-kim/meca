// Purpose: Verify the pinned helper and current Stable Chrome can be installed and executed on the host.
// Pattern: Opt-in real download and executable smoke test.
// Usage: python3 scripts/test/integration.py native owns the downloads and descriptor.
// Related: internal/tools/browser/runtime/install.go, internal/tools/browser/native_test.go.
package runtime

import (
	"os/exec"

	"encoding/json"
	"os"
	"runtime"
	"testing"
)

func TestNativeRuntime(t *testing.T) {
	state := os.Getenv("MECA_BROWSER_RUNTIME_STATE")
	if state == "" {
		t.Skip("explicit task directory required for runtime download")
	}
	helper, err := hostAgent()
	if err != nil {
		t.Fatal(err)
	}
	agent, err := install(t.Context(), downloadClient, state, helper)
	if err != nil {
		t.Fatal(err)
	}
	if output, err := exec.CommandContext(t.Context(), agent, "--version").CombinedOutput(); err != nil {
		t.Fatal(string(output), err)
	}
	chrome, err := latestStable(t.Context(), downloadClient, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	browser, err := install(t.Context(), downloadClient, state, chrome)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyChrome(t.Context(), browser, chrome.version); err != nil {
		t.Fatal(err)
	}
	if descriptor := os.Getenv("MECA_BROWSER_RUNTIME_DESCRIPTOR"); descriptor != "" {
		data, err := json.Marshal(struct{ Agent, Browser string }{agent, browser})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(descriptor, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("Browser:", browser)
}
