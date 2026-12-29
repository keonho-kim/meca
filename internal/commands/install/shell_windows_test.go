// Purpose: Check user PATH ownership without editing the registry.
// Pattern: Build-selected platform adapter.
// Usage: Exercise install, reinstall and removal alongside unrelated entries.
// Related: internal/commands/install/shell_windows.go.
package install

import (
	"os"
)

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

func TestWindowsRelocatedHome(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	names, err := profileNames(root, "")
	if err != nil || len(names) != 0 {
		t.Fatal(names, err)
	}
	changes, err := planProfiles(root, []string{environmentPath}, []registration{{Name: environmentPath}}, true)
	if err != nil || len(changes) != 0 {
		t.Fatal(changes, err)
	}
}
