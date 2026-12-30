// Purpose: Keep native runtime installation inside a disposable user profile.
// Pattern: Build-selected platform adapter.
// Usage: Tests that resolve a user home exercise the same paths on Windows and Unix.
// Related: internal/nativeruntime/install.go.
package testfs

import (
	"path/filepath"
	"testing"
)

func Home(t testing.TB, path string) {
	t.Helper()
	t.Setenv("HOME", path)
	t.Setenv("USERPROFILE", path)
}

// UnavailableTemp makes creation fail in the native temporary directory.
func UnavailableTemp(t *testing.T) {
	t.Helper()
	missing := filepath.Join(t.TempDir(), "unavailable")
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, missing)
	}
}
