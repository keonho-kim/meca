// Purpose: Move an entry atomically without replacing a destination on Linux.
// Pattern: Platform filesystem adapter.
// Usage: renameEntry supplies open directory descriptors.
// Related: internal/fileview/rename_entry.go.
package fileview

import (
	"os"

	"golang.org/x/sys/unix"
)

func renameNoReplace(from *os.File, name string, to *os.File, next string) (bool, error) {
	err := unix.Renameat2(int(from.Fd()), name, int(to.Fd()), next, unix.RENAME_NOREPLACE)
	return err == nil, err
}
