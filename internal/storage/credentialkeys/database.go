// Purpose: Open or atomically initialize the versioned database of local encryption keys.
// Pattern: Private SQLite resource lifecycle with immutable database identity.
// Usage: Store.Set initializes storage and Store.Get opens existing storage with crash recovery.
// Related: internal/storage/credentialkeys/files.go, internal/storage/credentialkeys/store.go.
package credentialkeys

import (
	"context"
	"database/sql"
	"errors"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/storage/privatedb"
)

const applicationID = 1296384834
const schema = `PRAGMA page_size=4096;
BEGIN IMMEDIATE;
CREATE TABLE keys(ref TEXT PRIMARY KEY CHECK(length(ref)=37),
material BLOB NOT NULL CHECK(typeof(material)='blob' AND length(material)=32)) WITHOUT ROWID;
PRAGMA user_version=1;
PRAGMA application_id=1296384834;
COMMIT;`

func (s Store) open(ctx context.Context, create bool) (db *sql.DB, resultErr error) {
	root, err := s.root(create)
	if err != nil {
		return nil, err
	}
	defer func() {
		resultErr = errors.Join(resultErr, root.Close())
		if resultErr != nil && db != nil {
			resultErr = errors.Join(resultErr, db.Close())
			db = nil
		}
	}()
	db, err = keysFormat.Open(ctx, root, create, nil)
	if err != nil {
		return nil, err
	}
	var pageSize int
	if err := db.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize); err != nil {
		return db, err
	}
	if pageSize != 4096 {
		return db, keysFormat.Unsupported
	}
	return db, nil
}

var keysFormat = privatedb.Format{
	Filename: Filename, Schema: schema, ApplicationID: applicationID, Version: 1,
	// EXTRA syncs journal removal before a ciphertext can reference its key.
	// 4096 pages at 4 KiB keep the key store within its separate 16 MiB bound.
	Pragmas:    []string{"synchronous(EXTRA)", "max_page_count(4096)"},
	SyncParent: true, CheckFile: privateFile, Unsupported: fault.Errorf(diag.LocalKeysUnsupportedStore),
}
