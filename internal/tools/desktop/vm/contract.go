// Purpose: Distinguish optional VM installation, template setup and execution preference.
// Pattern: Shared state contract for terminal and native settings.
// Usage: Probe without starting a guest. Each setup action is explicitly requested.
// Related: internal/tools/desktop/vm/template_darwin.go, internal/commands/extensions.
package vm

import (
	"encoding/hex"
	"runtime"
)

const Supported = runtime.GOOS == "darwin" && runtime.GOARCH == "arm64"
const managedMode = "macos:meca-base"

type Status struct {
	Phase    string `json:"phase"`
	Enabled  bool   `json:"enabled"`
	Override bool   `json:"override,omitempty"`
}

// ValidAction limits the native endpoint to the settings workflow.
// Provider arguments, sandbox names and local paths never come from the caller.
func ValidAction(action, key string) bool {
	if !Supported {
		return false
	}
	switch action {
	case "create", "open", "stop", "enable", "disable":
		return key == ""
	case "approve":
		if len(key) != 64 {
			return false
		}
		_, err := hex.DecodeString(key)
		return err == nil
	}
	return false
}
