// Purpose: Remove MECA-owned installation state and report actionable filesystem failures.
// Pattern: Uninstallation use case.
// Usage: cmd/meca invokes Uninstall before bootstrap, SQLite or terminal setup.
// Related: internal/commands/install/state.go, internal/commands/install/shell.go, internal/config/credentials/persistence.go.
package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

func Uninstall(ctx context.Context, home string) (err error) {
	defer func() { err = uninstallError(home, err) }()
	if err := ctx.Err(); err != nil {
		return err
	}
	lease, err := lockHome(home, true)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	root := lease.Home
	pending, exists, err := pendingRemoval(root)
	if err != nil {
		return err
	}
	info, err := root.Lstat(statefs.DirectoryName)
	if errors.Is(err, os.ErrNotExist) {
		if exists {
			return finishRemoval(ctx, root, pending)
		}
		if _, binaryErr := root.Lstat(binaryName); binaryErr == nil {
			return faults.Errorf(diagcatalog.InstallInstallationStateIsMissingRunMecaInstall)
		} else if !errors.Is(binaryErr, os.ErrNotExist) {
			return binaryErr
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return faults.Errorf(diagcatalog.InstallApplicationStateMustBeARealDirectory)
	}
	if err := lease.lockState(); err != nil {
		return err
	}
	// The lease is independent of the directory handle. Closing the latter
	// lets Windows remove the tree while both maintenance locks remain held.
	if err := lease.State.Close(); err != nil {
		return err
	}
	lease.State = nil
	if exists {
		return finishRemoval(ctx, root, pending)
	}
	r, err := loadReceipt(root)
	if err != nil {
		return err
	}
	if err := checkInstalledBinary(root, r.Digest); err != nil {
		return err
	}
	var names []string
	for _, registration := range r.Profiles {
		names = append(names, registration.Name)
	}
	profiles, err := planProfiles(root, names, r.Profiles, true)
	if err != nil {
		return err
	}
	for _, profile := range profiles {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := writeProfile(root, profile, true); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := publishRemoval(root, r.Digest); err != nil {
		return err
	}
	return finishRemoval(ctx, root, r.Digest)
}

func uninstallError(home string, err error) error {
	var known *faults.Error
	if errors.As(err, &known) {
		return err
	}
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) {
		return err
	}
	// os.Root reports names relative to the installation home. Make the
	// diagnostic actionable even when the user ran uninstall elsewhere.
	path := pathErr.Path
	if filepath.IsLocal(path) {
		path = filepath.Join(home, path)
	}
	switch {
	case errors.Is(err, os.ErrPermission):
		return faults.New(diagcatalog.PermissionDenied, diagcatalog.InstallRemovalAccessDenied, path, err)
	case errors.Is(err, syscall.EROFS):
		return faults.New(diagcatalog.FailedPrecondition, diagcatalog.InstallRemovalReadOnly, path, err)
	case filemeta.InUse(err):
		return faults.New(diagcatalog.FailedPrecondition, diagcatalog.InstallRemovalBusy, path, err)
	default:
		return faults.New(faults.Code(err), diagcatalog.InstallRemovalPathFailed, path, err)
	}
}
