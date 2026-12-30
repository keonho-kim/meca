// Purpose: Bind the controlled exit test to its own managed Windows browser.
// Pattern: Native process adapter with direct parent and executable identity checks.
// Usage: TestNativeBrowserLifetime supplies the fixture daemon PID.
// Related: internal/tools/browser/native_lifetime_test.go.
package browser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func closeTestChrome(t *testing.T, parent int) {
	t.Helper()
	exe := os.Getenv("MECA_BROWSER_EXECUTABLE")
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snap)
	var p windows.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for err = windows.Process32First(snap, &p); err == nil; err = windows.Process32Next(snap, &p) {
		if p.ParentProcessID != uint32(parent) || !strings.EqualFold(windows.UTF16ToString(p.ExeFile[:]), filepath.Base(exe)) {
			continue
		}
		child, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, p.ProcessID)
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(child)
		var path [windows.MAX_LONG_PATH]uint16
		n := uint32(len(path))
		if err := windows.QueryFullProcessImageName(child, 0, &path[0], &n); err != nil {
			t.Fatal(err)
		}
		actual, err := os.Stat(windows.UTF16ToString(path[:n]))
		expected, check := os.Stat(exe)
		if err != nil || check != nil || !os.SameFile(actual, expected) {
			t.Fatal("unexpected managed browser executable")
		}
		if err := windows.TerminateProcess(child, 1); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("owned Chrome child not found", err)
}
