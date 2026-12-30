// Purpose: Stage a verified release and hand installation to its executable with guaranteed temporary cleanup.
// Pattern: Upgrade use case with explicit resource ownership.
// Usage: The maintenance CLI passes its authenticated release client to Run.
// Related: internal/commands/upgrade/release.go, internal/commands/install/install.go, cmd/meca/upgrade.go.
package upgrade

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/commands/install"
	"github.com/keonho-kim/meca/internal/config/statefs"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Result struct {
	Version        string
	AlreadyCurrent bool
	Report         string
}

func Run(ctx context.Context, home string, client *Client) (result Result, err error) {
	installed := install.BinaryPath(home)
	info, err := os.Lstat(installed)
	if err != nil {
		return result, faults.Errorf(diagcatalog.UpgradeReadInstalledMECABinaryRunMecaInstall, err)
	}
	if !info.Mode().IsRegular() {
		return result, faults.Errorf(diagcatalog.UpgradeUpgradeRequiresAnInstalledRegularMECABinary)
	}
	root, err := statefs.Open(filepath.Join(home, statefs.DirectoryName))
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	name := ".upgrade-" + rand.Text()
	if err := root.Mkdir(name, 0700); err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, root.RemoveAll(name)) }()
	stage, err := root.OpenRoot(name)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, stage.Close()) }()
	result.Version, err = client.fetch(ctx, stage, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return result, err
	}
	candidate := filepath.Join(stage.Name(), "meca")
	previous, err := executableHash(installed)
	if err != nil {
		return result, err
	}
	next, err := executableHash(candidate)
	if err != nil {
		return result, err
	}
	result.AlreadyCurrent = previous == next
	// Reinstall even identical bytes: refresh unchanged prompts and bundled skills.
	command := exec.CommandContext(ctx, candidate, "install", "--migrate-sessions")
	command.Env = append(os.Environ(), "HOME="+home)
	// Give the installer time to roll back its open SQLite transaction.
	command.Cancel = func() error { return command.Process.Signal(os.Interrupt) }
	command.WaitDelay = 10 * time.Second
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return result, errors.Join(ctx.Err(), err)
	}
	result.Report = strings.TrimSpace(string(output))
	if err != nil {
		return result, faults.Errorf(diagcatalog.UpgradeReleaseInstallationFailed, result.Version, err, result.Report)
	}
	return result, nil
}

func executableHash(path string) (digest [sha256.Size]byte, err error) {
	file, err := os.Open(path)
	if err != nil {
		return digest, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	hash := sha256.New()
	count, err := io.Copy(hash, io.LimitReader(file, maxArchiveBytes+1))
	if count > maxArchiveBytes {
		return digest, faults.Errorf(diagcatalog.UpgradeMECAExecutableExceedsMiB)
	}
	copy(digest[:], hash.Sum(nil))
	return digest, err
}
