// Purpose: Keep native runtime installation inside a disposable user profile.
// Pattern: Build-selected platform adapter.
// Usage: Tests that resolve a user home exercise the same paths on Windows and Unix.
// Related: internal/nativeruntime/install.go.
package testfs

import "testing"

func Home(t testing.TB, path string) {
	t.Helper()
	t.Setenv("HOME", path)
	t.Setenv("USERPROFILE", path)
}
