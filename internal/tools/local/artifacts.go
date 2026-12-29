//go:build unix || windows

// Purpose: Own captured-log directories and reclaim only captures whose process lease has ended.
// Pattern: Filesystem lifecycle adapter.
// Usage: Executor initialization acquires a capture lease; Close releases it after workers join.
// Related: internal/tools/local/executor.go, internal/tools/local/output.go.
package local

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/keonho-kim/meca/internal/filemeta"
)

func newArtifacts() (path string, lease *os.File, err error) {
	base, err := artifactRoot()
	if err != nil {
		return "", nil, err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return "", nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	guard, err := root.OpenFile("directory.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return "", nil, err
	}
	defer func() { err = errors.Join(err, guard.Close()) }()
	if err = filemeta.Lock(guard, true, true); err != nil {
		return "", nil, err
	}
	if err := sweepCaptures(base, root, time.Now()); err != nil {
		return "", nil, err
	}
	path, err = os.MkdirTemp(base, "capture-")
	if err != nil {
		return "", nil, err
	}
	lease, err = os.OpenFile(filepath.Join(path, "owner.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err == nil {
		err = filemeta.Lock(lease, true, false)
	}
	if err != nil {
		if lease != nil {
			err = errors.Join(err, lease.Close())
		}
		return "", nil, errors.Join(err, os.RemoveAll(path))
	}
	return path, lease, nil
}

// The directory lock serializes owners across processes. Avoid scanning every
// live lease for each peer admitted in the same burst.
var captureSweep struct {
	sync.Mutex
	base string
	last time.Time
}

func sweepCaptures(base string, root *os.Root, now time.Time) error {
	captureSweep.Lock()
	defer captureSweep.Unlock()
	if captureSweep.base == base && now.Sub(captureSweep.last) < time.Minute {
		return nil
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "capture-") {
			continue
		}
		child, openErr := root.OpenRoot(entry.Name())
		if errors.Is(openErr, os.ErrNotExist) {
			continue
		}
		if openErr != nil {
			return openErr
		}
		owner, openErr := child.OpenFile("owner.lock", os.O_RDWR, 0)
		if closeErr := child.Close(); closeErr != nil {
			if owner != nil {
				closeErr = errors.Join(closeErr, owner.Close())
			}
			return closeErr
		}
		if errors.Is(openErr, os.ErrNotExist) {
			if err = root.RemoveAll(entry.Name()); err != nil {
				return err
			}
			continue
		}
		if openErr != nil {
			return openErr
		}
		lockErr := filemeta.Lock(owner, true, false)
		if lockErr == nil {
			err = errors.Join(owner.Close(), root.RemoveAll(entry.Name()))
			if err != nil {
				return err
			}
			continue
		}
		if closeErr := owner.Close(); closeErr != nil {
			return closeErr
		}
		if !errors.Is(lockErr, syscall.EWOULDBLOCK) && !errors.Is(lockErr, syscall.EAGAIN) {
			return lockErr
		}
	}

	captureSweep.base, captureSweep.last = base, now
	return nil
}
