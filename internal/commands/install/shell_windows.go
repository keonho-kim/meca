// Purpose: Register a per-user Windows PATH entry and remove only MECA-owned entries.
// Pattern: Build-selected platform adapter.
// Usage: Install plans a receipt before publishing the binary and environment change.
// Related: internal/commands/install/install.go.
package install

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const environmentPath = "HKCU/Environment/Path"

type profileChange struct {
	registration
	before, after string
	kind          uint32
}

func validProfile(name string) bool { return name == environmentPath }
func profileNames(root *os.Root, _ string) ([]string, error) {
	profile, err := windows.KnownFolderPath(windows.FOLDERID_Profile, 0)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(filepath.Clean(root.Name()), filepath.Clean(profile)) {
		return nil, nil
	}
	return []string{environmentPath}, nil
}

func pathValue() (string, uint32, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", 0, nil
	}
	if err != nil {
		return "", 0, err
	}
	defer key.Close()
	value, kind, err := key.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		return "", 0, nil
	}
	return value, kind, err
}

func pathChange(before, dir string, owned, remove bool) (after string, record bool) {
	parts := strings.Split(before, ";")
	for i, entry := range parts {
		if !strings.EqualFold(filepath.Clean(strings.Trim(entry, "\"")), dir) {
			continue
		}
		if !owned {
			return before, false
		}
		if remove && entry == dir {
			return strings.Join(append(parts[:i], parts[i+1:]...), ";"), true
		}
		return before, true
	}
	if remove {
		return before, false
	}
	if before == "" {
		return dir, true
	}
	return before + ";" + dir, true
}

func planProfiles(root *os.Root, names []string, previous []registration, remove bool) ([]profileChange, error) {
	if len(names) == 0 {
		return nil, nil
	}
	// A relocated or test home never edits the interactive user's registry.
	allowed, err := profileNames(root, "")
	if err != nil || len(allowed) == 0 {
		return nil, err
	}
	dir := filepath.Dir(BinaryPath(root.Name()))
	if strings.ContainsAny(dir, ";%") {
		return nil, fault.Errorf(diag.InstallRegistrationBoundaryChanged, environmentPath)
	}
	before, kind, err := pathValue()
	if err != nil {
		return nil, err
	}
	after, record := pathChange(before, dir, len(previous) > 0, remove)
	if !record {
		return nil, nil
	}
	owner := registration{Name: environmentPath, Created: kind == 0}
	if len(previous) > 0 {
		owner = previous[0]
	}
	return []profileChange{{owner, before, after, kind}}, nil
}

func writeProfile(_ *os.Root, change profileChange, remove bool) error {
	if change.before == change.after {
		return nil
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	value, kind, err := pathValue()
	if err != nil {
		return err
	}
	if value != change.before || kind != change.kind {
		return fault.Errorf(diag.InstallChangedDuringInstallationRetryWithTheCurrent, environmentPath)
	}
	switch {
	case remove && change.Created && change.after == "":
		err = key.DeleteValue("Path")
	case kind == registry.SZ:
		err = key.SetStringValue("Path", change.after)
	default:
		err = key.SetExpandStringValue("Path", change.after)
	}
	if err != nil {
		return err
	}
	// WM_SETTINGCHANGE tells Explorer to refresh the environment for new terminals.
	name, _ := windows.UTF16PtrFromString("Environment")
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(0xffff, 0x1a, 0, uintptr(unsafe.Pointer(name)), 2, 1000, 0)
	return nil
}
