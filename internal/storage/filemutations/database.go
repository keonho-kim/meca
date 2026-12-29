// Purpose: Own private, bounded file-effect receipt databases without modifying conversation formats.
// Pattern: Atomic SQLite publication and one owned connection.
// Usage: The server composition root opens one ledger per canonical workspace and closes it last.
// Related: internal/storage/filemutations/ledger.go, internal/config/statefs/files.go.
package filemutations

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/storage/privatedb"
)

const schema = `PRAGMA application_id=1296388682; PRAGMA user_version=1;
CREATE TABLE receipts(id BLOB PRIMARY KEY CHECK(length(id)=32),digest BLOB NOT NULL CHECK(length(digest)=32),charge INTEGER NOT NULL CHECK(charge BETWEEN 0 AND 16384),body BLOB NOT NULL CHECK(length(body)<=16384));
CREATE TABLE budget(id INTEGER PRIMARY KEY CHECK(id=1),entries INTEGER NOT NULL,bytes INTEGER NOT NULL);
INSERT INTO budget VALUES(1,0,0);`

type Ledger struct{ db *sql.DB }

var mutationsFormat = privatedb.Format{
	Filename: "mutations.db", Schema: schema, ApplicationID: 1296388682, Version: 1,
	Pragmas:   []string{"synchronous(FULL)", "cache_size(-1024)", "wal_autocheckpoint(128)", "max_page_count(16384)"},
	CheckFile: checkHeader, Unsupported: fault.New(diag.IntegrityFailed, diag.FileMutationStorage),
}

// The ledger's identity is fixed at publication. Check before issuing writable pragmas.
func checkHeader(root *os.Root, name string) error {
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fault.New(diag.IntegrityFailed, diag.FileMutationStorage)
	}
	file, err := root.Open(name)
	if err != nil {
		return err
	}
	var header [100]byte
	_, readErr := file.ReadAt(header[:], 0)
	if err := errors.Join(readErr, file.Close()); err != nil {
		return err
	}
	if string(header[:16]) != "SQLite format 3\x00" || binary.BigEndian.Uint32(header[60:64]) != 1 || binary.BigEndian.Uint32(header[68:72]) != 1296388682 {
		return fault.New(diag.IntegrityFailed, diag.FileMutationStorage)
	}
	return nil
}

func Open(ctx context.Context, directory string) (result *Ledger, resultErr error) {
	defer func() {
		if resultErr != nil && result != nil {
			resultErr = errors.Join(resultErr, result.Close())
			result = nil
		}
	}()
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	locked, err := statefs.OpenLocked(ctx, absolute)
	if err != nil {
		return nil, err
	}
	defer func() { resultErr = errors.Join(resultErr, locked.Close()) }()
	db, err := mutationsFormat.Open(ctx, locked.Root, true, nil)
	if err != nil {
		return nil, err
	}
	if _, err = db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &Ledger{db: db}, nil
}
func (l *Ledger) Close() error { return l.db.Close() }
