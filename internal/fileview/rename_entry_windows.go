// Purpose: Rename a verified entry relative to two pinned directories without replacing a destination.
// Pattern: Build-selected platform adapter.
// Usage: Mutation checks supply one leaf name per directory.
// Related: internal/fileview/entry_mutation.go.
package fileview

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func renameEntry(source *os.Root, name string, destination *os.Root, next string) (applied bool, resultErr error) {
	from, err := source.Open(".")
	if err != nil {
		return false, err
	}
	defer from.Close()
	to, err := destination.Open(".")
	if err != nil {
		return false, err
	}
	defer to.Close()
	src, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return false, err
	}
	dest, err := windows.UTF16FromString(next)
	if err != nil {
		return false, err
	}
	attr := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(from.Fd()), ObjectName: src}
	attr.Length = uint32(unsafe.Sizeof(attr))
	var h windows.Handle
	var status windows.IO_STATUS_BLOCK
	if err = windows.NtCreateFile(&h, windows.DELETE, &attr, &status, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN, windows.FILE_OPEN_REPARSE_POINT, 0, 0); err != nil {
		return false, err
	}
	defer func() { resultErr = errors.Join(resultErr, windows.CloseHandle(h)) }()
	type rename struct {
		flags  uint32
		root   windows.Handle
		length uint32
		first  uint16
	}
	buf := make([]byte, int(unsafe.Offsetof(rename{}.first))+2*len(dest))
	v := (*rename)(unsafe.Pointer(&buf[0]))
	v.root = windows.Handle(to.Fd())
	v.length = uint32((len(dest) - 1) * 2)
	copy(unsafe.Slice(&v.first, len(dest)), dest)
	err = windows.NtSetInformationFile(h, &status, &buf[0], uint32(len(buf)), windows.FileRenameInformation)
	if errors.Is(err, windows.STATUS_OBJECT_NAME_COLLISION) {
		err = os.ErrExist
	}
	return err == nil, err
}
