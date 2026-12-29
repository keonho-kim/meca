// Purpose: Bind a verified executable to its volume, file index and NT change time.
// Pattern: Build-selected platform adapter.
// Usage: Native tools retain a validation receipt only while the executable remains unchanged.
// Related: internal/nativeruntime/install.go.
package nativeruntime

import (
	"os"
	"unsafe"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"golang.org/x/sys/windows"
)

const Suffix = ".exe"

type identity struct {
	path   string
	device uint32
	inode  uint64
	change int64
}

func trustedDirectory(path string, info os.FileInfo) bool {
	return info.IsDir() && filemeta.Private(path, info)
}

func identify(path string) (identity, error) {
	f, err := filemeta.OpenLeaf(nil, path, os.O_RDONLY, 0)
	if err != nil {
		return identity{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return identity{}, err
	}
	if !filemeta.Executable(info) || !filemeta.Private(path, info) {
		return identity{}, fault.New(diag.RuntimeIntegrityFailed, diag.RuntimeIntegrity)
	}
	h := windows.Handle(f.Fd())
	var id windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(h, &id); err != nil {
		return identity{}, err
	}
	var basic [5]int64
	if err = windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))); err != nil {
		return identity{}, err
	}
	return identity{path, id.VolumeSerialNumber, uint64(id.FileIndexHigh)<<32 | uint64(id.FileIndexLow), basic[3]}, nil
}
