// Purpose: Normalize Windows aliases including DOS short names before checking protected paths.
// Pattern: Build-selected platform adapter.
// Usage: Canonical resolves existing components before adding missing suffixes.
// Related: internal/tools/local/filesystem/paths.go.
package filesystem

import (
	"os"
	"strings"

	"github.com/keonho-kim/meca/internal/platform"
	"golang.org/x/sys/windows"
)

func physicalPath(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return "", err
		}
		if n < uint32(len(buf)) {
			result := strings.TrimPrefix(windows.UTF16ToString(buf[:n]), "\\\\?\\")
			if strings.HasPrefix(result, "UNC\\") {
				result = "\\\\" + strings.TrimPrefix(result, "UNC\\")
			}
			if !platform.ValidWorkspacePath(result) {
				return "", os.ErrPermission
			}
			return result, nil
		}
		buf = make([]uint16, n+1)
	}
}
