//go:build unix

// Purpose: Own captured-log directories and reclaim only captures whose process lease has ended.
// Pattern: Filesystem lifecycle adapter.
// Usage: Executor initialization acquires a capture lease; Close releases it after workers join.
// Related: internal/tools/local/executor.go, internal/tools/local/output.go.
package local

import (
	"fmt"
	"os"
	"path/filepath"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"golang.org/x/sys/unix"
)

func artifactRoot() (string, error) {
	base := filepath.Join(os.TempDir(), fmt.Sprintf("meca-output-%d", os.Getuid()))
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	var info unix.Stat_t
	if err := unix.Lstat(base, &info); err != nil {
		return "", err
	}
	if info.Uid != uint32(os.Getuid()) || info.Mode&unix.S_IFMT != unix.S_IFDIR || info.Mode&0077 != 0 {
		return "", faults.Errorf(diagcatalog.LocalCapturedOutputDirectoryMustBePrivateAnd)
	}
	return base, nil
}
