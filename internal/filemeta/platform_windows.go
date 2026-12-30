// Purpose: Bind leaf reads to regular Windows files and reject reparse points.
// Pattern: Build-selected platform adapter.
// Usage: Callers supply a pinned root or an already resolved absolute path.
// Related: internal/filemeta/info.go.
package filemeta

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const Nonblock = 0

func Identity(info os.FileInfo) (uint64, uint64, bool) {
	attr, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return 0, 0, false
	}
	return uint64(attr.CreationTime.HighDateTime), uint64(attr.CreationTime.LowDateTime), true
}

func ChangedAt(info os.FileInfo) int64 { return info.ModTime().UnixNano() }
func Reparse(info os.FileInfo) bool {
	attr, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return !ok || attr.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

func OpenLeaf(root *os.Root, name string, flags int, mode os.FileMode) (*os.File, error) {
	stat, open := os.Lstat, os.OpenFile
	if root != nil {
		stat, open = root.Lstat, root.OpenFile
	}
	originalFlags := flags
	before, err := stat(name)
	if err != nil {
		if flags&os.O_CREATE == 0 || !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		flags |= os.O_EXCL
	} else if Reparse(before) {
		return nil, os.ErrPermission
	}
	f, info, err := Inspect(open(name, flags, mode))
	if errors.Is(err, os.ErrExist) && originalFlags&os.O_EXCL == 0 && before == nil {
		// A concurrent creator won. Revalidate its leaf without creating again.
		return OpenLeaf(root, name, originalFlags&^os.O_CREATE, mode)
	}
	if err != nil {
		return nil, err
	}
	after, err := stat(name)
	if err != nil || Reparse(after) || !os.SameFile(after, info) || before != nil && !os.SameFile(before, info) {
		return nil, errors.Join(os.ErrPermission, err, f.Close())
	}
	return f, nil
}

func OpenDirectory(root *os.Root, name string) (*os.File, error) {
	f, info, err := Inspect(OpenLeaf(root, name, os.O_RDONLY, 0))
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.Join(syscall.ENOTDIR, f.Close())
	}
	return f, nil
}

// FlushFileBuffers requires write access and cannot flush a directory.
// The publisher flushes the complete file before replacing its name.
func SyncDir(*os.File) error           { return nil }
func Executable(info os.FileInfo) bool { return info.Mode().IsRegular() && !Reparse(info) }

func Lock(f *os.File, exclusive, wait bool) error {
	var flags uint32
	if exclusive {
		flags = windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	if !wait {
		flags |= windows.LOCKFILE_FAIL_IMMEDIATELY
	}
	err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return syscall.EWOULDBLOCK
	}
	return err
}

// Scratch opens a new handle exclusively. No other process can reopen it,
// and the OS removes its name even if MECA exits without running defers.
func Scratch(prefix string) (*os.File, error) {
	name := filepath.Join(os.TempDir(), prefix+rand.Text())
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE, 0, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_TEMPORARY|windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), name), nil
}

// ChangeStamp distinguishes metadata changes even when a caller restores mtime.
// The handle binds NT change time and file identity to the inspected object.
func ChangeStamp(root *os.Root, name string, info os.FileInfo) (int64, error) {
	f, err := root.Open(name)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if !os.SameFile(current, info) {
		return 0, os.ErrInvalid
	}
	return HandleChangeStamp(f, current)
}

// HandleChangeStamp uses the same open file for the bytes and NT change time.
func HandleChangeStamp(f *os.File, _ os.FileInfo) (int64, error) {
	var basic [5]int64
	if err := windows.GetFileInformationByHandleEx(windows.Handle(f.Fd()), windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))); err != nil {
		return 0, err
	}
	return basic[3], nil
}

// Pin obtains the file ID while the selected object is open. On Windows
// path-based FileInfo may defer loading the ID until the first SameFile.
func Pin(path string) (os.FileInfo, int64, error) {
	f, info, err := Inspect(OpenLeaf(nil, path, os.O_RDONLY, 0))
	if err != nil {
		return nil, 0, err
	}
	stamp, err := HandleChangeStamp(f, info)
	return info, stamp, errors.Join(err, f.Close())
}

func InUse(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
