// Purpose: Own one database connection, codec and handle-scoped cache/deletion leases.
// Pattern: Repository lifecycle boundary.
// Usage: Sessions opens a Store for the selected session; the caller closes it after workers stop.
// Related: internal/storage/sqlite/catalog.go, internal/storage/sqlite/session.go, internal/storage/sqlite/schema.go.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	recordcontent "github.com/keonho-kim/meca/internal/storage/content"
	"github.com/keonho-kim/meca/internal/storage/privatedb"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

type Store struct {
	boardRoot     *Store
	closeOnce     sync.Once
	closeErr      error
	deletionLease *SessionLease
	writerLease   *SessionLease
	teamContent   teamContentCache
	latestEvent   atomic.Int64
	room          *Store
	teamLease     *teamContentCache
	codec         recordcontent.Codec
	objective     objectiveCache
	usageOnce     sync.Once
	usagePool     *usageProjections
	usageIdentity os.FileInfo
	usage         *usageProjection
	localUsage    usageProjection
	db            *sql.DB
	path          string
	session       sessionstate.Session
}

func (s *Store) Session() sessionstate.Session { return s.session }

// ClaimSession binds the writer to this store until Close. Acquire it before
// publishing the store or starting any worker.
func (s *Store) ClaimSession() error {
	lease, err := s.LeaseSession()
	if err == nil {
		s.writerLease = lease
	}
	return err
}
func (s *Store) Close() error {
	s.closeOnce.Do(func() {
		s.closeErr = errors.Join(s.db.Close(), s.codec.Close())
		if s.writerLease != nil {
			s.closeErr = errors.Join(s.closeErr, s.writerLease.Close())
		}
		if s.deletionLease != nil {
			s.closeErr = errors.Join(s.closeErr, s.deletionLease.Close())
		}
		if s.teamLease != nil {
			s.teamLease.release()
			s.teamLease = nil
		}
		s.teamContent.clear()
	})
	return s.closeErr
}

func connect(ctx context.Context, path string, readOnly bool) (*sql.DB, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, faults.Errorf(diagcatalog.SqliteSessionDatabaseMustBeARegularFile, path)
	}
	mode := privatedb.ReadOnly
	pragmas := []string{"foreign_keys(1)"}
	if !readOnly {
		mode = privatedb.Immediate
		if runtime.GOOS == "windows" {
			if !filemeta.Own(path, info) {
				return nil, os.ErrPermission
			}
			if !filemeta.Private(path, info) {
				if err := filemeta.Protect(path, false); err != nil {
					return nil, err
				}
			}
		} else if err := os.Chmod(path, 0600); err != nil {
			return nil, err
		}
		// SQLite enforces the main-file ceiling atomically across all handles.
		pages, err := sessionPageLimit(path)
		if err != nil {
			return nil, err
		}
		pragmas = append(pragmas, "max_page_count("+strconv.FormatInt(pages, 10)+")", "journal_size_limit(16777216)", "wal_autocheckpoint(256)")
	}
	return privatedb.Connect(ctx, path, mode, pragmas...)
}

func checkSchema(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version != schemaVersion {
		return faults.Errorf(diagcatalog.SqliteUnsupportedSessionDatabaseSchemaRequiredExistingContents, version, schemaVersion)
	}
	return checkSchemaRevisions(ctx, db, "")
}
