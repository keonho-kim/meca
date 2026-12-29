// Purpose: Verify failed creation cannot expose a partial store or replace a competing publisher.
// Pattern: Real SQLite publication in a private test directory.
// Usage: go test ./internal/storage/privatedb.
// Related: internal/storage/privatedb/database.go.
package privatedb

import (
	"database/sql"
	"errors"
	"os"
	"testing"
)

func TestPublicationRecovery(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	rejected := errors.New("unexpected database")
	format := Format{Filename: "test.db", Schema: "PRAGMA application_id=1; PRAGMA user_version=1; CREATE TABLE owner(id INTEGER)", ApplicationID: 1, Version: 1, CheckFile: PrivateFile(rejected), Unsupported: rejected}
	ctx := t.Context()
	interrupted := errors.New("interrupted")
	if _, err := format.Open(ctx, root, true, func(*sql.DB) error { return interrupted }); !errors.Is(err, interrupted) {
		t.Fatal(err)
	}
	if _, err := format.Open(ctx, root, false, nil); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("partial database visible", err)
	}
	winner, err := format.Open(ctx, root, true, func(late *sql.DB) error {
		first, err := format.Open(ctx, root, true, nil)
		if err != nil {
			return err
		}
		_, err = first.Exec("INSERT INTO owner VALUES (1)")
		if err = errors.Join(err, first.Close()); err != nil {
			return err
		}
		_, err = late.Exec("INSERT INTO owner VALUES (2)")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	defer winner.Close()
	var id int
	if err := winner.QueryRow("SELECT id FROM owner").Scan(&id); err != nil || id != 1 {
		t.Fatal("first publication was lost", id, err)
	}
}
