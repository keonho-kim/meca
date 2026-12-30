// Purpose: Run the same fixture effects in the platform's native shell.
// Pattern: Test-only platform adapter.
// Usage: Use portable commands directly and choose explicitly for shell-specific syntax.
// Related: internal/tools/local/process, internal/testfs/home.go.
package testfs

import "runtime"

func Shell(posix, powershell string) string {
	if runtime.GOOS == "windows" {
		return powershell
	}
	return posix
}

var WaitForRelease = Shell(
	"printf begin; while [ ! -f release ]; do sleep 0.02; done; printf finished",
	"[Console]::Write('begin'); while (!(Test-Path release)) { Start-Sleep -Milliseconds 20 }; [Console]::Write('finished')",
)
