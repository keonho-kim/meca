//go:build darwin || linux

// Purpose: Validate executable ownership, permissions and inode metadata.
// Pattern: Build-selected platform adapter.
// Usage: Resolve checks the unpacked binary before trusting its digest.
// Related: internal/nativeruntime/install.go.
package nativeruntime

import (
	"os"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"golang.org/x/sys/unix"
)

// The kernel change time catches modifications
// even when a replacement restores the original size and modification time.
type identity struct {
	path   string
	device uint64
	inode  uint64
	change unix.Timespec
}

func identify(path string) (identity, error) {
	var stat unix.Stat_t
	if err := unix.Lstat(path, &stat); err != nil {
		return identity{}, err
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Mode&0777 != 0700 || stat.Uid != uint32(os.Geteuid()) {
		return identity{}, fault.New(diag.RuntimeIntegrityFailed, diag.RuntimeIntegrity)
	}
	return identity{path, uint64(stat.Dev), stat.Ino, stat.Ctim}, nil
}

const Suffix = ""

func trustedDirectory(path string, info os.FileInfo) bool {
	return info.IsDir() && info.Mode().Perm()&0022 == 0
}
