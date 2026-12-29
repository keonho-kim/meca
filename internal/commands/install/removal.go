// Purpose: Complete private-state removal while allowing empty mounted state roots to remain.
// Pattern: Irreversible uninstall state transition with a durable ownership marker.
// Usage: Uninstall resumes pending removal; startup and Install reject an unfinished removal.
// Related: internal/commands/install/uninstall.go, internal/commands/install/install.go, cmd/meca/main.go.
package install

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/keonho-kim/meca/internal/atomicfile"
	"github.com/keonho-kim/meca/internal/config/statefs"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

const removalName = ".meca-uninstall"

func pendingRemoval(root *os.Root) (string, bool, error) {
	info, err := root.Lstat(removalName)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() || !filemeta.Private(filepath.Join(root.Name(), removalName), info) || info.Size() != 65 {
		return "", false, faults.Errorf(diagcatalog.InstallInvalidPrivateRemovalMarker)
	}
	body, _, _, err := readFile(root, removalName)
	if err != nil {
		return "", false, err
	}
	if len(body) != 65 {
		return "", false, faults.Errorf(diagcatalog.InstallRemovalMarkerChangedWhileReading)
	}
	digest := string(body[:64])
	decoded, err := hex.DecodeString(digest)
	if err != nil || len(decoded) != 32 || body[64] != '\n' {
		return "", false, faults.Errorf(diagcatalog.InstallInvalidRemovalIdentity)
	}
	return digest, true, nil
}

func publishRemoval(root *os.Root, digest string) (resultErr error) {
	// Direct execution can create state before an installation receipt exists.
	if digest == "" {
		digest = strings.Repeat("0", 64)
	}
	return atomicfile.Publish(root, ".meca-uninstall-", 0600, func(f *os.File) error {
		if err := filemeta.Protect(f.Name(), false); err != nil {
			return err
		}
		_, err := f.WriteString(digest + "\n")
		return err
	}, func(tmp string) error {
		if err := root.Link(tmp, removalName); err != nil {
			return err
		}
		return atomicfile.SyncDirectory(root, ".")
	})
}

func finishRemoval(ctx context.Context, root *os.Root, digest string) error {
	if err := checkInstalledBinary(root, digest); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// The home lease and durable marker prevent startup from recreating state
	// after interrupted removal. All credential material belongs to this state.
	if err := removeStateDirectory(root); err != nil {
		return err
	}
	if err := atomicfile.SyncDirectory(root, "."); err != nil {
		return err
	}
	// Private state is gone. Finish removal even if cancellation arrives now.
	if err := checkInstalledBinary(root, digest); err != nil {
		return err
	}
	if err := root.Remove(binaryName); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := atomicfile.SyncDirectory(root, ".local/bin"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := root.Remove(removalName); err != nil {
		return err
	}
	return atomicfile.SyncDirectory(root, ".")
}

func removeStateDirectory(root *os.Root) (resultErr error) {
	removeErr := root.RemoveAll(statefs.DirectoryName)
	if !errors.Is(removeErr, syscall.EBUSY) {
		return removeErr
	}
	// A mounted state root cannot be removed. Accept it only after verifying
	// that no entries remain; nested mounts and failed file deletions still fail.
	directory, err := root.Open(statefs.DirectoryName)
	if err != nil {
		return errors.Join(removeErr, err)
	}
	defer func() { resultErr = errors.Join(resultErr, directory.Close()) }()
	names, err := directory.Readdirnames(1)
	if len(names) != 0 {
		return removeErr
	}
	if !errors.Is(err, io.EOF) {
		return errors.Join(removeErr, err)
	}
	// The mounted filesystem must persist its deletions before the home
	// filesystem clears the pending-removal marker.
	return filemeta.SyncDir(directory)
}

func checkNoPending(root *os.Root) error {
	_, exists, err := pendingRemoval(root)
	if err != nil {
		return err
	}
	if exists {
		return faults.Errorf(diagcatalog.InstallRemovalUnfinished)
	}
	return nil
}
