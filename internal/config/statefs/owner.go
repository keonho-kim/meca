//go:build linux || darwin || windows

// Purpose: Verify application directories belong to the current user.
// Pattern: Filesystem trust boundary.
// Usage: Used before opening or tightening private state permissions.
// Related: internal/config/statefs/root.go, internal/config/statefs/lease_windows.go.
package statefs

import (
	"os"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

// CheckOwner rejects a state entry owned by another user.
func CheckOwner(path string, info os.FileInfo) error {
	if !filemeta.Own(path, info) {
		return faults.Errorf(diagcatalog.StatefsApplicationStateMustBelongToTheCurrent)
	}
	return nil
}
