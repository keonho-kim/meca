// Purpose: Read the current user locale when the terminal does not supply one.
// Pattern: Build-selected platform adapter.
// Usage: System resolves environment preferences first.
// Related: internal/tui/locale/system.go.
package locale

import (
	"context"
	"unsafe"

	"golang.org/x/sys/windows"
)

func nativeLanguage(context.Context) string {
	var name [85]uint16 // LOCALE_NAME_MAX_LENGTH
	n, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName").Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(name[:n])
}
