//go:build !windows

// Purpose: Expose a disposable test fixture through POSIX mode bits.
// Pattern: Build-selected platform adapter.
// Usage: Tests of private key and token stores.
// Related: internal/filemeta/platform_unix.go.
package testfs

import (
	"os"
	"path/filepath"
)

func Expose(path string, directory bool) error {
	if directory {
		return os.Chmod(path, 0755)
	}
	return os.Chmod(path, 0644)
}

func PrivateFile(path string) error { return os.Chmod(path, 0600) }

func BlockRemoval(path string) (func() error, error) {
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0500); err != nil {
		return nil, err
	}
	return func() error { return os.Chmod(dir, 0700) }, nil
}
