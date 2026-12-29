//go:build linux || darwin || windows

// Purpose: Hold one process owner per session database using native file locks.
// Pattern: Resource lifecycle boundary.
// Usage: Store.Close releases claimed writers and read guards after workers stop.
// Related: internal/storage/sqlite/lease_test.go, internal/storage/sqlite/schema_test.go, cmd/meca/main.go.
package sqlite

import (
	"errors"
	"os"
	"path/filepath"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

type SessionLease struct{ file *os.File }

func openConversationDeletionLock(path string) (*SessionLease, error) {
	file, err := openLock(path, true)
	if err != nil {
		return nil, err
	}
	return &SessionLease{file: file}, nil
}

func openConversationReadLock(path string) (*SessionLease, error) {
	file, err := openLock(path, false)
	if err != nil {
		return nil, faults.New(diagcatalog.Conflict, diagcatalog.UIDeletePending)
	}
	return &SessionLease{file: file}, nil
}

// LeaseServer reserves durable request status ownership for one canonical project.
// The composition root keeps this lease until all server work has joined.
func (s *Sessions) LeaseServer(project string) (*SessionLease, error) {
	directory, _, err := s.projectDirectory(project, true)
	if err != nil {
		return nil, err
	}
	file, err := openLock(filepath.Join(directory, ".server.lock"), true)
	if err != nil {
		return nil, faults.Errorf(diagcatalog.SqliteServerOwnershipUnavailableAnotherMECAServerMay, err)
	}
	return &SessionLease{file: file}, nil
}

func (s *Store) LeaseSession() (*SessionLease, error) {
	file, err := openLock(s.path+".lock", true)
	if err != nil {
		return nil, faults.Errorf(diagcatalog.SqliteConversationLockUnavailableAnotherMECAProcessMay, err)
	}
	// Opening SQLite precedes ownership acquisition. Deletion may have completed
	// in that interval; never allow a detached handle to become a new writer.
	info, err := os.Lstat(s.path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.Join(err, file.Close(), faults.New(diagcatalog.NotFound, diagcatalog.UIDeletePending))
	}
	if _, err := os.Lstat(filepath.Join(filepath.Dir(s.path), ".deleted", s.session.ID)); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.Join(err, file.Close(), faults.New(diagcatalog.NotFound, diagcatalog.UIDeletePending))
	}
	return &SessionLease{file: file}, nil
}
func (l *SessionLease) Close() error { return l.file.Close() }
func openLock(path string, exclusive bool) (*os.File, error) {
	// Private state is owned and checked by bootstrap. Reject a replaced leaf symlink.
	file, err := filemeta.OpenLeaf(nil, path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = filemeta.Lock(file, exclusive, false); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}
