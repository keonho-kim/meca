// Purpose: Exercise unsafe filesystem objects and public key permissions.
// Pattern: Build-selected platform adapter.
// Usage: Used only by credential key tests.
// Related: internal/storage/credentialkeys/store_test.go.
package credentialkeys

import (
	"os"
	"testing"
)

var unsafeFiles = []string{"public", "public directory", "directory"}

func replaceKey(t *testing.T, path, value, _ string) error {
	// A directory in place of a key must fail even without developer-mode link privileges.
	return os.Mkdir(path, 0700)
}
