// Purpose: Open and atomically publish small, versioned SQLite stores under a private root.
// Pattern: Single-connection lifecycle shared by application ledgers and credential stores.
// Usage: Owners supply their format, per-file checks and connection policy. They retain the root.
// Related: internal/config/statefs/files.go, internal/storage/serverrequests/database.go.
package privatedb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/platform"
	_ "modernc.org/sqlite"
)

// Format owns the database identity. Session databases have a separate migration
// protocol and must never enter this create-if-missing path.
type Format struct {
	Filename, Schema       string
	ApplicationID, Version int
	Pragmas                []string
	Access                 Access
	SyncParent             bool
	CheckFile              func(*os.Root, string) error
	Unsupported            error
}

// PrivateFile rejects links and files accessible to other users.
func PrivateFile(invalid error) func(*os.Root, string) error {
	return func(root *os.Root, name string) error {
		info, err := root.Lstat(name)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !filemeta.Private(filepath.Join(root.Name(), name), info) {
			return invalid
		}
		return nil
	}
}

// Open never creates over unsupported data. Even a read may need a writable
// connection for recovery after a crash, so always open an existing file in rw mode.
func (f Format) Open(ctx context.Context, root *os.Root, create bool, seed func(*sql.DB) error) (*sql.DB, error) {
	if err := f.CheckFile(root, f.Filename); err != nil {
		if !create || !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err := f.publish(ctx, root, seed); err != nil {
			return nil, err
		}
		if err := f.CheckFile(root, f.Filename); err != nil {
			return nil, err
		}
	}
	db, err := f.connect(ctx, root, f.Filename)
	if err != nil {
		return nil, err
	}
	var version, id int
	err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version)
	if err == nil {
		err = db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&id)
	}
	if err == nil && (id != f.ApplicationID || version != f.Version) {
		err = f.Unsupported
	}
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

func (f Format) connect(ctx context.Context, root *os.Root, name string) (*sql.DB, error) {
	path, err := filepath.Abs(filepath.Join(root.Name(), name))
	if err != nil {
		return nil, err
	}
	return Connect(ctx, path, f.Access, f.Pragmas...)
}

type Access uint8

const (
	ReadWrite Access = iota
	ReadOnly
	Immediate
)

// Connect opens one existing SQLite file. Store owners validate paths and supply
// the schema-specific settings, including limits on WAL and database size.
func Connect(ctx context.Context, path string, mode Access, pragmas ...string) (*sql.DB, error) {
	u := platform.FileURL(path)
	q := url.Values{"mode": {"rw"}}
	if mode == ReadOnly {
		q.Set("mode", "ro")
	} else if mode == Immediate {
		q.Set("_txlock", "immediate")
	}
	q.Add("_pragma", "busy_timeout(5000)")
	for _, pragma := range pragmas {
		q.Add("_pragma", pragma)
	}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

// Only link a closed, complete database. A concurrent publisher can win, but
// its file must pass the same checks as an existing store before it is used.
func (f Format) publish(ctx context.Context, root *os.Root, seed func(*sql.DB) error) (err error) {
	name := ".pending-" + f.Filename + "-" + rand.Text()
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Remove(name)) }()
	info, statErr := file.Stat()
	if statErr == nil {
		statErr = filemeta.Protect(file.Name(), false)
	}
	if err := errors.Join(statErr, file.Close()); err != nil {
		return err
	}
	// Opening by path is required by the SQLite driver. A replacement
	// between staging and initialization must never receive our schema.
	current, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !os.SameFile(info, current) || !current.Mode().IsRegular() || !filemeta.Private(filepath.Join(root.Name(), name), current) {
		return f.Unsupported
	}
	db, err := f.connect(ctx, root, name)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, f.Schema)
	if err == nil && seed != nil {
		err = seed(db)
	}
	if err = errors.Join(err, db.Close()); err != nil {
		return err
	}
	if current, err := root.Lstat(name); err != nil {
		return err
	} else if !os.SameFile(info, current) {
		return f.Unsupported
	}
	if err := root.Link(name, f.Filename); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := statefs.SyncDirectory(root); err != nil || !f.SyncParent {
		return err
	}
	parent, err := os.OpenRoot(filepath.Dir(root.Name()))
	if err != nil {
		return err
	}
	return errors.Join(statefs.SyncDirectory(parent), parent.Close())
}
