// Purpose: Keep the installation and its private state stable throughout use or replacement.
// Pattern: Ordered directory leases with one owner for cleanup on partial acquisition.
// Usage: Startup and skill search share the home lock. Maintenance requests exclusive access.
// Related: cmd/meca/main.go, internal/commands/develop/search.go, internal/config/statefs/lease_unix.go.
package install

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/config/statefs"
)

// Lease holds the home lock even when removal has already deleted the state directory.
type Lease struct {
	Home, State         *os.Root
	homeLock, stateLock *os.File
	exclusive           bool
}

// OpenSkills protects installed references without creating application state.
func OpenSkills(home string) (*Lease, error) { return readyHome(home, false) }

// OpenRuntime excludes installation and removal until all session resources close.
func OpenRuntime(home string) (*Lease, error) { return readyState(home, false) }

func readyState(home string, exclusive bool) (*Lease, error) {
	l, err := readyHome(home, exclusive)
	if err != nil {
		return nil, err
	}
	if err := l.lockState(); err != nil {
		return nil, errors.Join(err, l.Close())
	}
	// Recheck under both locks before bootstrap or installation changes state.
	if err := checkNoPending(l.Home); err != nil {
		return nil, errors.Join(err, l.Close())
	}
	return l, nil
}

func readyHome(home string, exclusive bool) (*Lease, error) {
	l, err := lockHome(home, exclusive)
	if err != nil {
		return nil, err
	}
	if err := checkNoPending(l.Home); err != nil {
		return nil, errors.Join(err, l.Close())
	}
	return l, nil
}

// Only Uninstall can resume a pending removal. It checks for missing state
// before taking the second lock, so cleanup never recreates a removed directory.
func lockHome(home string, exclusive bool) (*Lease, error) {
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	lock, err := statefs.Lease(root, exclusive)
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return &Lease{Home: root, homeLock: lock, exclusive: exclusive}, nil
}

func (l *Lease) lockState() error {
	state, err := statefs.Open(filepath.Join(l.Home.Name(), statefs.DirectoryName))
	if err != nil {
		return err
	}
	lock, err := statefs.Lease(state, l.exclusive)
	if err != nil {
		return errors.Join(err, state.Close())
	}
	l.State, l.stateLock = state, lock
	return nil
}

func (l *Lease) Close() error {
	var err error
	if l.stateLock != nil {
		err = l.stateLock.Close()
	}
	if l.State != nil {
		err = errors.Join(err, l.State.Close())
	}
	return errors.Join(err, l.homeLock.Close(), l.Home.Close())
}
