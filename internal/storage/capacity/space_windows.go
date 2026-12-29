// Purpose: Check free bytes available to this Windows account.
// Pattern: Build-selected platform adapter.
// Usage: Persistent allocation keeps the same reserve across filesystems.
// Related: internal/storage/capacity/space_unix.go.
package capacity

import (
	"golang.org/x/sys/windows"
)

func CheckFree(path string, minimum uint64) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var free uint64
	if err = windows.GetDiskFreeSpaceEx(p, &free, nil, nil); err != nil {
		return err
	}
	if free < minimum {
		return ErrLimit
	}
	return nil
}
