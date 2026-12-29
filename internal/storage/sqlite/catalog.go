// Purpose: Create and select session database files without a separate session registry.
// Pattern: Filesystem-backed session lifecycle.
// Usage: Startup opens ~/.meca/sessions, then calls Create or Open.
// Related: internal/storage/sqlite/store.go, internal/storage/sqlite/conversations.go, internal/config/statefs/root.go.
package sqlite

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

type Sessions struct {
	directory string
	pages     conversationPages
	usage     usageProjections
}

func OpenSessions(directory string) (*Sessions, error) {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	root, err := statefs.Open(absolute)
	if err != nil {
		return nil, err
	}
	if err := root.Close(); err != nil {
		return nil, err
	}
	return &Sessions{directory: absolute}, nil
}
func (s *Sessions) Open(ctx context.Context, project, id string) (store *Store, resultErr error) {
	return s.open(ctx, project, id, false)
}

// OpenWriter acquires an existing session exclusively and closes the database on contention.
func (s *Sessions) OpenWriter(ctx context.Context, project, id string) (*Store, error) {
	store, err := s.Open(ctx, project, id)
	if err != nil {
		return nil, err
	}
	if err := store.ClaimSession(); err != nil {
		return nil, errors.Join(err, store.Close())
	}
	return store, nil
}

func (s *Sessions) OpenRead(ctx context.Context, project, id string) (*Store, error) {
	return s.open(ctx, project, id, true)
}

func (s *Sessions) open(ctx context.Context, project, id string, readOnly bool) (store *Store, resultErr error) {
	defer func() {
		if errors.Is(resultErr, os.ErrNotExist) {
			resultErr = errors.Join(sessionstate.ErrNotFound, resultErr)
		}
	}()
	if !sessionstate.ValidID(id) {
		return nil, faults.Errorf(diagcatalog.SqliteInvalidSessionID)
	}
	directory, canonical, err := s.projectDirectory(project, false)
	if err != nil {
		return nil, err
	}
	return s.openFile(ctx, filepath.Join(directory, id+".db"), id, canonical, readOnly)
}

func (s *Sessions) openFile(ctx context.Context, path, id, canonical string, readOnly bool) (store *Store, resultErr error) {
	directory := filepath.Dir(path)
	if _, err := os.Lstat(path); err != nil {
		return nil, err
	}
	lease, err := openConversationReadLock(path + ".guard")
	if err != nil {
		return nil, err
	}
	defer func() {
		if store == nil {
			resultErr = errors.Join(resultErr, lease.Close())
		}
	}()
	if _, err := os.Lstat(filepath.Join(directory, ".deleted", id)); err == nil {
		return nil, sessionstate.ErrNotFound
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	db, err := connect(ctx, path, readOnly)
	if err != nil {
		return nil, err
	}
	c, err := readConversation(ctx, db, id)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	group, err := sessionstate.ProjectKey(c.ProjectRoot)
	if err != nil || group != filepath.Base(directory) || canonical != "" && c.ProjectRoot != canonical {
		return nil, errors.Join(faults.Errorf(diagcatalog.SqliteSessionProjectDoesNotMatchItsStorage), db.Close())
	}
	if !readOnly {
		if _, err := db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err != nil {
			return nil, errors.Join(err, db.Close())
		}
	}
	identity, err := os.Stat(path)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &Store{db: db, path: path, session: c.Session, deletionLease: lease, usagePool: &s.usage, usageIdentity: identity}, nil
}
func (s *Sessions) Create(ctx context.Context, project, display string) (store *Store, err error) {
	if err := sessionstate.CheckProject(project, display); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	directory, project, err := s.projectDirectory(project, true)
	if err != nil {
		return nil, err
	}
	reservation, err := s.reserveSession(ctx, directory, project)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, reservation.Close()) }()
	id := "session_" + rand.Text()
	// Publish a complete, closed database atomically. Directory scans never see a
	// half-initialized session; no central catalogue or bootstrap lock is needed.
	temporary, err := os.CreateTemp(directory, ".pending-*.db")
	if err != nil {
		return nil, err
	}
	path := temporary.Name()
	defer func() {
		if path != "" {
			if e := os.Remove(path); e != nil && !errors.Is(e, os.ErrNotExist) {
				err = errors.Join(err, e)
			}
		}
	}()
	if err := temporary.Close(); err != nil {
		return nil, err
	}
	db, err := connect(ctx, path, false)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return nil, errors.Join(err, tx.Rollback(), db.Close())
	}
	if err := recordSchemaRevisions(ctx, tx); err != nil {
		return nil, errors.Join(err, tx.Rollback(), db.Close())
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO sessions(id,project_root,display_root,created_at,updated_at) VALUES(?,?,?,?,?)", id, project, display, now, now); err != nil {
		return nil, errors.Join(err, tx.Rollback(), db.Close())
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", schemaVersion)); err != nil {
		return nil, errors.Join(err, tx.Rollback(), db.Close())
	}
	if err := errors.Join(tx.Commit(), db.Close()); err != nil {
		return nil, err
	}
	reservation.Publish()
	if err := os.Link(path, filepath.Join(directory, id+".db")); err != nil {
		return nil, err
	}
	// Remove the staging link before SQLite opens the published name. A
	// Windows connection can deny deletion of every link to the same file.
	if err := os.Remove(path); err != nil {
		return nil, err
	}
	path = ""
	directoryFile, err := os.Open(directory)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(filemeta.SyncDir(directoryFile), directoryFile.Close()); err != nil {
		return nil, err
	}
	return s.Open(ctx, project, id)
}
