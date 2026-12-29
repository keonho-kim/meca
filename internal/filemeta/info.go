// Purpose: Inspect the descriptor actually opened and compare file snapshots.
// Pattern: Filesystem metadata boundary independent of path resolution.
// Usage: Callers choose how to open files and apply their own policy, size and hash checks.
// Related: internal/tools/local/version.go, internal/skills/files.go, internal/config/bootstrap/skill_manifest.go.
package filemeta

import (
	"errors"
	"os"
	"syscall"
)

// Inspect takes ownership of an open result. Only a successful caller owns a file to close.
func Inspect(file *os.File, err error) (*os.File, os.FileInfo, error) {
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, nil, errors.Join(err, file.Close())
	}
	return file, info, nil
}

// SameSnapshot checks identity, size and modification time. Callers requiring
// content equality also compare the digest or a stronger revision.
func SameSnapshot(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func ChangedAt(info os.FileInfo) int64 {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}
	return changedAt(stat)
}
