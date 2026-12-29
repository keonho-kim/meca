//go:build linux || darwin

// Purpose: Protect active state from installation or deletion by another MECA process.
// Pattern: Owned directory lease.
// Usage: Startup holds a shared lease; install and uninstall acquire exclusive leases.
// Related: internal/config/statefs/root.go, cmd/meca/main.go, internal/commands/install/install.go.
package statefs

import (
	"errors"
	"os"
	"syscall"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func ProtectDirectory(dir *os.File) error {
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	const bits = os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky
	if info.Mode()&bits == 0700 {
		return nil
	}
	return dir.Chmod(0700)
}

func Lease(root *os.Root, exclusive bool) (*os.File, error) {
	file, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	flags := syscall.LOCK_SH | syscall.LOCK_NB
	if exclusive {
		flags = syscall.LOCK_EX | syscall.LOCK_NB
	}
	if err := syscall.Flock(int(file.Fd()), flags); err != nil {
		return nil, errors.Join(faults.Errorf(diagcatalog.StatefsAnotherMECAProcessIsUsingApplicationState, err), file.Close())
	}
	return file, nil
}
