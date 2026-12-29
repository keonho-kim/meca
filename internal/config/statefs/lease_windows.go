// Purpose: Acquire shared or exclusive Windows directory leases.
// Pattern: Build-selected platform adapter.
// Usage: Use the volume and directory ID so aliases use one lock and uninstall can remove the directory.
// Related: internal/config/statefs/lock.go.
package statefs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"golang.org/x/sys/windows"
)

func ProtectDirectory(dir *os.File) error {
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	if !filemeta.Own(filepath.Clean(dir.Name()), info) {
		return os.ErrPermission
	}
	if filemeta.Private(filepath.Clean(dir.Name()), info) {
		return nil
	}
	if err := filemeta.Protect(filepath.Clean(dir.Name()), true); err != nil {
		return err
	}
	if !filemeta.Private(filepath.Clean(dir.Name()), info) {
		return os.ErrPermission
	}
	return nil
}

func Lease(root *os.Root, exclusive bool) (*os.File, error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	var id windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(windows.Handle(dir.Fd()), &id)
	if err = errors.Join(err, dir.Close()); err != nil {
		return nil, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	area, err := Open(filepath.Join(cache, "MECA", "locks"))
	if err != nil {
		return nil, err
	}
	defer area.Close()
	name := fmt.Sprintf("%x-%x-%x.lock", id.VolumeSerialNumber, id.FileIndexHigh, id.FileIndexLow)
	f, err := filemeta.OpenLeaf(area, name, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err = filemeta.Lock(f, exclusive, false); err != nil {
		return nil, errors.Join(fault.Errorf(diag.StatefsAnotherMECAProcessIsUsingApplicationState, err), f.Close())
	}
	return f, nil
}
