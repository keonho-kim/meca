// Purpose: Open or atomically publish a private, versioned credential database without replacing unsupported data.
// Pattern: SQLite resource lifecycle and filesystem trust boundary.
// Usage: config/credentials supplies its private state directory and local key adapter.
// Related: internal/config/statefs/root.go, internal/storage/credentialstore/store.go.
package credentialstore

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/storage/privatedb"
)

const Filename = "credentials.db"
const schema = `CREATE TABLE credentials(
ref TEXT PRIMARY KEY,
scope TEXT NOT NULL CHECK(length(scope) BETWEEN 1 AND 128),
key_ref TEXT NOT NULL CHECK(length(key_ref)=37),
sealed BLOB NOT NULL CHECK(length(sealed) BETWEEN 29 AND 2076)
);
PRAGMA user_version=1;
PRAGMA application_id=1296384833;`

func Open(ctx context.Context, directory string, keys Keys, create bool) (store *Store, resultErr error) {
	if keys == nil {
		return nil, faults.Errorf(diagcatalog.CredentialstoreKeyStorageIsRequired)
	}
	directory, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	root, err := statefs.Open(directory)
	if err != nil {
		return nil, err
	}
	defer func() {
		resultErr = errors.Join(resultErr, root.Close())
		if resultErr != nil && store != nil {
			resultErr = errors.Join(resultErr, store.Close())
			store = nil
		}
	}()
	db, err := credentials.Open(ctx, root, create, nil)
	if err != nil {
		return nil, err
	}
	return &Store{db: db, keys: keys, directory: directory}, nil
}

var credentials = privatedb.Format{
	Filename: Filename, Schema: schema, ApplicationID: 1296384833, Version: 1,
	Pragmas:     []string{"synchronous(FULL)", "secure_delete(1)"},
	CheckFile:   privatedb.PrivateFile(faults.Errorf(diagcatalog.CredentialstoreCredentialDatabaseMustBeAPrivateRegular)),
	Unsupported: faults.Errorf(diagcatalog.CredentialstoreUnsupportedCredentialDatabaseExistingContentsWerePreserved),
}
