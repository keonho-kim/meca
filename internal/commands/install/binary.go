// Purpose: Publish MECA's executable and verify ownership before replacement or removal.
// Pattern: Filesystem adapter.
// Usage: Installation copies one binary into the user's local bin directory.
// Related: internal/commands/install/install.go, internal/commands/install/state.go.
package install

import (
	"crypto/sha256"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/atomicfile"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

const maxBinaryBytes = 256 * 1024 * 1024

// BinaryPath is the user-owned installation location shared by install and upgrade.
func BinaryPath(home string) string { return filepath.Join(home, binaryName) }

// streamBinary checks the open file before reading and bounds growth during copying.
// Installation verifies the bytes it actually published against the earlier digest.
func streamBinary(path string, destination io.Writer) (digest string, err error) {
	file, info, err := filemeta.Inspect(os.OpenFile(path, os.O_RDONLY|filemeta.Nonblock, 0))
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if !info.Mode().IsRegular() || info.Size() > maxBinaryBytes {
		return "", faults.Errorf(diagcatalog.InstallExecutableMustBeARegularFileWithin)
	}
	hash := sha256.New()
	var out io.Writer = hash
	if destination != nil {
		out = io.MultiWriter(destination, hash)
	}
	size, err := io.Copy(out, io.LimitReader(file, maxBinaryBytes+1))
	if err != nil || size > maxBinaryBytes {
		return "", errors.Join(err, faults.Errorf(diagcatalog.InstallCouldNotHashBoundedExecutable))
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func checkInstalledBinary(root *os.Root, expected string) error {
	info, err := root.Lstat(binaryName)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return faults.Errorf(diagcatalog.InstallInstalledMecaMustBeARegularFile)
	}
	path := filepath.Join(root.Name(), binaryName)
	digest, err := streamBinary(path, nil)
	if err != nil {
		return err
	}
	if expected != "" && digest == expected {
		return nil
	}
	// Interrupted updates may leave a different MECA build than the recorded one.
	build, err := buildinfo.ReadFile(path)
	if err == nil && build.Path == "github.com/keonho-kim/meca/cmd/meca" && build.Main.Path == "github.com/keonho-kim/meca" {
		return nil
	}
	return faults.Errorf(diagcatalog.InstallBelongsToAnotherProgramOrWasReplaced, path)
}

func copyBinary(root *os.Root, source, expected string) (err error) {
	if info, err := root.Lstat(binaryName); err == nil {
		if src, err := os.Stat(source); err == nil && os.SameFile(info, src) {
			return nil
		}
	}
	if err := root.MkdirAll(".local/bin", 0755); err != nil {
		return err
	}
	return atomicfile.Publish(root, ".local/bin/.meca-install-", 0755, func(file *os.File) error {
		digest, err := streamBinary(source, file)
		if err != nil {
			return err
		}
		if digest != expected {
			return faults.Errorf(diagcatalog.InstallExecutableChangedDuringInstallation)
		}
		return nil
	}, func(tmp string) error { return root.Rename(tmp, binaryName) })
}
