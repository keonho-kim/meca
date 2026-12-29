// Purpose: Resolve Windows PowerShell from the system directory without searching the project.
// Pattern: Build-selected platform adapter.
// Usage: Desktop adapters use the inbox Windows PowerShell runtime for Windows Forms.
// Related: internal/tui/clipboard/native_windows.go.
package platform

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

func WindowsPowerShell() (string, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), nil
}
