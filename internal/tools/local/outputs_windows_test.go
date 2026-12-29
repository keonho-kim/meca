// Purpose: Exercise PowerShell parameter binding without executing the submitted script.
// Pattern: Build-selected platform adapter.
// Usage: The Windows runner checks native redirection and scheduling.
// Related: internal/tools/local/outputs.ps1.
package local

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestWindowsShellAnalysis(t *testing.T) {
	sentinel := filepath.Join(t.TempDir(), "not executed.txt")
	scripts := []string{
		"Set-Content -Path 'src/a b.txt' -Value abc",
		"'data' | Out-File -Encoding utf8 'name with space.txt'",
		"Write-Output 'not > a file' 2>&1",
		"Get-ChildItem >> 'logs/results.txt'",
		"Set-Content -Value 1 -LiteralPath 'name[1]'",
		"Move-Item 'a' 'b'; Add-Content c,d text",
		"Set-Content $target 'x'",
		fmt.Sprintf("Set-Content -Value (New-Item -Path '%s') -Path out", sentinel),
	}
	result, err := bindOutputs(t.Context(), scripts)
	if err != nil {
		t.Fatal(err)
	}
	expected := [][]string{{"src/a b.txt"}, {"name with space.txt"}, nil, {"logs/results.txt"}, {"name[1]"}, {"a", "b", "c", "d"}}
	for i, want := range expected {
		if result[i].Unknown || !slices.Equal(result[i].Paths, want) {
			t.Errorf("script %d: got %+v want %v", i, result[i], want)
		}
	}
	if !result[6].Unknown {
		t.Error("lost dynamic target")
	}
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatal("binder ran code")
	}
}
