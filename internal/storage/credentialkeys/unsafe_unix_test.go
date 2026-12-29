//go:build !windows

// Purpose: Exercise unsafe filesystem objects and public key permissions.
// Pattern: Build-selected platform adapter.
// Usage: Used only by credential key tests.
// Related: internal/storage/credentialkeys/store_test.go.
package credentialkeys

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

var unsafeFiles = []string{"public", "symlink", "fifo", "directory symlink", "public directory"}

func replaceKey(t *testing.T, path, value, problem string) error {
	if problem == "fifo" {
		return syscall.Mkfifo(path, 0600)
	}
	target := filepath.Join(t.TempDir(), "outside-key")
	if err := os.WriteFile(target, []byte(value), 0600); err != nil {
		return err
	}
	return os.Symlink(target, path)
}
