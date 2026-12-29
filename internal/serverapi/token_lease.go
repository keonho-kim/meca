//go:build linux || darwin || windows

// Purpose: Reserve one server publisher for a token path without locking unrelated application state.
// Pattern: Caller-owned process-shared file lease.
// Usage: The server composition root holds this lease until its listener and workspaces stop.
// Related: cmd/meca/server.go, internal/serverapi/token.go.
package serverapi

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

func LeaseTokenFile(path string) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	name := filepath.Base(path) + ".lock"
	file, err := filemeta.OpenLeaf(root, name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if errors.Is(err, os.ErrExist) {
		file, err = filemeta.OpenLeaf(root, name, os.O_RDWR, 0600)
	} else if err == nil {
		if err = filemeta.Protect(file.Name(), false); err != nil {
			return nil, errors.Join(err, file.Close(), root.Close())
		}
	}
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	if err := root.Close(); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	info, err := file.Stat()
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	if !info.Mode().IsRegular() || !filemeta.Private(file.Name(), info) || !filemeta.Own(file.Name(), info) {
		return nil, errors.Join(fault.New(diag.FailedPrecondition, diag.ServerTokenLeasePrivate), file.Close())
	}
	if err := filemeta.Lock(file, true, false); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, errors.Join(fault.New(diag.Conflict, diag.ServerTokenPublisherOwned), file.Close())
		}
		return nil, errors.Join(fault.New(diag.FailedPrecondition, diag.ServerTokenLockFailed, err), file.Close())
	}
	// Keep the lock inode in place after close; unlinking it would split future owners.
	return file, nil
}
