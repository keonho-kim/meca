// Purpose: Validate the embedded Chrome file version without launching a GUI.
// Pattern: Build-selected platform adapter.
// Usage: Managed browser installation verifies before publishing.
// Related: internal/tools/browser/runtime/managed.go.
package runtime

import (
	"context"
	"fmt"
	"runtime"
	"unsafe"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"golang.org/x/sys/windows"
)

func verifyChrome(ctx context.Context, path, version string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var zero windows.Handle
	n, err := windows.GetFileVersionInfoSize(path, &zero)
	if err != nil {
		return err
	}
	if n == 0 || n > 1<<20 {
		return fault.Errorf(diag.BrowserStableVerification)
	}
	data := make([]byte, n)
	ptr := unsafe.Pointer(&data[0])
	if err := windows.GetFileVersionInfo(path, 0, n, ptr); err != nil {
		return err
	}
	defer runtime.KeepAlive(data)
	var v *windows.VS_FIXEDFILEINFO
	if err := windows.VerQueryValue(ptr, "\\", unsafe.Pointer(&v), &n); err != nil {
		return err
	}
	if v == nil || n < uint32(unsafe.Sizeof(*v)) || v.Signature != 0xfeef04bd {
		return fault.Errorf(diag.BrowserStableVerification)
	}
	if fmt.Sprintf("%d.%d.%d.%d", v.FileVersionMS>>16, uint16(v.FileVersionMS), v.FileVersionLS>>16, uint16(v.FileVersionLS)) != version {
		return fault.Errorf(diag.BrowserStableVerification)
	}
	return ctx.Err()
}
