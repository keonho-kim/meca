// Purpose: Open and verify the private application directory owned by the current user.
// Pattern: Filesystem trust boundary.
// Usage: Used by config, prompts, bootstrap and SQLite session-directory discovery under ~/.meca.
// Related: internal/config/statefs/files.go, internal/config/statefs/owner.go, internal/config/config.go.
package statefs

import (
	"errors"
	"os"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

// DirectoryName is the private application directory under the user's home.
const DirectoryName = ".meca"

func Open(directory string) (*os.Root, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, faults.Errorf(diagcatalog.InstallApplicationStateMustBeARealDirectory)
	}
	if err := CheckOwner(directory, info); err != nil {
		return nil, err
	}
	return OpenVerified(directory, info, func(dir *os.File, current os.FileInfo) error {
		if err := CheckOwner(directory, current); err != nil {
			return err
		}
		return ProtectDirectory(dir)
	})
}

// OpenVerified pins a directory and verifies its identity before applying the caller's access policy.
func OpenVerified(directory string, expected os.FileInfo, check func(*os.File, os.FileInfo) error) (*os.Root, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	file, current, err := filemeta.Inspect(root.Open("."))
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	if !os.SameFile(expected, current) {
		err = faults.Errorf(diagcatalog.StatefsApplicationDirectoryChangedDuringInitialization)
	} else {
		err = check(file, current)
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return root, nil
}
