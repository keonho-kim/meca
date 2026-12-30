// Purpose: Own and close filesystem roots for file view tests.
// Pattern: Shared resource fixture.
// Usage: Call openTestRoot with the test's temporary directory.
// Related: internal/fileview/reader.go, internal/fileview/editor_probe_test.go.
package fileview

import (
	"os"
	"testing"
)

func openTestRoot(t testing.TB, directory string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}
