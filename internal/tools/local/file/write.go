// Purpose: Atomically publish prepared file bytes using a temporary sibling file.
// Pattern: Filesystem write adapter.
// Usage: Prepared local mutations call Write with the original filesystem permissions.
// Related: internal/tools/local/mutations.go.
package file

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

func Write(root *os.Root, path string, content []byte, mode os.FileMode, replace bool, validate func() error) (err error) {
	parent := filepath.Dir(path)
	if err := root.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	temporary := filepath.Join(parent, ".meca-write-"+rand.Text())
	file, err := root.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer func() {
		if removeErr := root.Remove(temporary); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	_, writeErr := file.Write(content)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	if err := validate(); err != nil {
		return err
	}
	if !replace {
		// A racing creator must win over this new file without being overwritten.
		return root.Link(temporary, path)
	}
	return root.Rename(temporary, path)
}
