// Purpose: Atomically publish prepared file bytes using a temporary sibling file.
// Pattern: Filesystem write adapter.
// Usage: Prepared local mutations call Write with the original filesystem permissions.
// Related: internal/tools/local/mutations.go.
package file

import (
	"os"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/atomicfile"
)

func Write(root *os.Root, path string, content []byte, mode os.FileMode, replace bool, validate func() error) (err error) {
	parent := filepath.Dir(path)
	if err := root.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	prefix := filepath.Join(parent, ".meca-write-")
	return atomicfile.Publish(root, prefix, mode, atomicfile.Bytes(content), func(tmp string) error {
		if err := validate(); err != nil {
			return err
		}
		if replace {
			return root.Rename(tmp, path)
		}
		// A racing creator must win without being overwritten.
		return root.Link(tmp, path)
	})
}
