//go:build !windows && !linux && !darwin

// Purpose: Reject state locking outside the supported Unix platforms.
// Pattern: Platform boundary.
// Usage: Used by database or session startup on unsupported targets.
// Related: internal/storage/sqlite/locks.go, cmd/meca/main.go.
package sqlite

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type SessionLease struct{}

func unsupportedLock() (*SessionLease, error) {
	return nil, faults.Errorf(diagcatalog.SqliteSessionLockingRequiresLinuxOrMacOS)
}

func (*Sessions) LeaseServer(string) (*SessionLease, error) {
	return nil, faults.Errorf(diagcatalog.SqliteServerLockingRequiresLinuxOrMacOS)
}

func (*Store) LeaseSession() (*SessionLease, error) {
	return unsupportedLock()
}
func (*SessionLease) Close() error {
	return faults.Errorf(diagcatalog.SqliteSessionLockingRequiresLinuxOrMacOS)
}

func openConversationDeletionLock(string) (*SessionLease, error) {
	return unsupportedLock()
}
func openConversationReadLock(string) (*SessionLease, error) {
	return unsupportedLock()
}
