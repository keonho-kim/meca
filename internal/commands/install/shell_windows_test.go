// Purpose: Check user PATH ownership without editing the registry.
// Pattern: Build-selected platform adapter.
// Usage: Exercise install, reinstall and removal alongside unrelated entries.
// Related: internal/commands/install/shell_windows.go.
package install

import "testing"

func TestWindowsPathOwnership(t *testing.T) {
	dir := "C:\\Users\\name with space\\.local\\bin"
	original := "%SystemRoot%\\System32;D:\\Tools;"
	next, own := pathChange(original, dir, false, false)
	if !own || next != original+";"+dir {
		t.Fatal(next)
	}
	if again, record := pathChange(next, dir, true, false); !record || again != next {
		t.Fatal(again)
	}
	if got, ok := pathChange(next+";C:\\more", dir, true, true); !ok || got != original+";C:\\more" {
		t.Fatal(got)
	}
	if _, own := pathChange("c:/users/name with space/.local/bin", dir, false, false); own {
		t.Fatal("claimed pre-existing path")
	}
}
