// Purpose: Select a local directory with a native folder dialog.
// Pattern: Build-selected platform adapter.
// Usage: The picker returns UTF-8 and terminates with the request.
// Related: internal/desktop/folderpicker/picker.go.
package folderpicker

import (
	"context"

	"github.com/keonho-kim/meca/internal/platform"
)

func pick(ctx context.Context) (string, error) {
	path, err := platform.WindowsPowerShell()
	if err != nil {
		return "", err
	}
	return run(ctx, path, "-NoProfile", "-NonInteractive", "-STA", "-Command", `$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Windows.Forms
$d=New-Object System.Windows.Forms.FolderBrowserDialog
try {if($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK){[Console]::Write($d.SelectedPath)}}finally{$d.Dispose()}`)
}
