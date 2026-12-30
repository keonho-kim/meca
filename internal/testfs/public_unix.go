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

func SetRemovable(path string, enabled bool) error {
	mode := os.FileMode(0500)
	if enabled {
		mode = 0700
	}
	return os.Chmod(filepath.Dir(path), mode)
}
