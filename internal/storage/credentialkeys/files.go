// Purpose: Enforce ownership and private filesystem access for local encryption-key storage.
// Pattern: Filesystem trust boundary with descriptor identity checks.
// Usage: The key database adapter validates directories and files before SQLite access.
// Related: internal/storage/credentialkeys/database.go, internal/config/statefs/root.go.
package credentialkeys

import (
	"errors"
	"os"
	"syscall"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

func (s Store) root(create bool) (*os.Root, error) {
	if create {
		return statefs.Open(s.Directory)
	}
	info, err := os.Lstat(s.Directory)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || !private(info) {
		return nil, fault.Errorf(diag.LocalKeysPrivateDirectory)
	}
	return statefs.OpenVerified(s.Directory, info, func(_ *os.File, current os.FileInfo) error {
		if !private(current) {
			return fault.Errorf(diag.LocalKeysPrivateDirectory)
		}
		return nil
	})
}

func privateFile(root *os.Root, name string) (resultErr error) {
	file, info, err := filemeta.Inspect(root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0))
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, file.Close()) }()
	if !info.Mode().IsRegular() || !private(info) {
		return fault.Errorf(diag.LocalKeysPrivateFile)
	}
	return nil
}

func private(info os.FileInfo) bool {
	return info.Mode().Perm()&0077 == 0 && statefs.CheckOwner(info) == nil
}
