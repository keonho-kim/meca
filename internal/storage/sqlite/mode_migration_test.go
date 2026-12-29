// Purpose: Verify execution mode upgrades preserve selections and reject conflicts atomically.
// Pattern: Session database migration integration test.
// Usage: go test ./internal/storage/sqlite -run TestSessionMigrationPreservesMode.
// Related: internal/storage/sqlite/team_mode.go, internal/storage/sqlite/migration_runner_test.go.
package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/work"
)

func TestSessionMigrationPreservesModeAndRejectsConflicts(t *testing.T) {
	for _, tc := range []struct {
		team, swarm int
		want        work.Mode
	}{{1, 0, work.Team}, {0, 1, work.Swarm}, {1, 1, work.Single}} {
		store := testStore(t)
		ctx := t.Context()
		id, path, project := store.Session().ID, store.path, store.Session().ProjectRoot
		_, err := store.db.ExecContext(ctx, `DELETE FROM schema_revisions WHERE revision='29.execution_mode';
        ALTER TABLE sessions ADD COLUMN team_enabled INTEGER NOT NULL DEFAULT 0;
        ALTER TABLE session_options DROP COLUMN execution_mode;
        ALTER TABLE session_options ADD COLUMN swarm INTEGER NOT NULL DEFAULT 0;`)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = store.db.ExecContext(ctx, "UPDATE sessions SET team_enabled=?", tc.team); err != nil {
			t.Fatal(err)
		}
		if _, err = store.db.ExecContext(ctx, "UPDATE session_options SET swarm=?, title='Saved', pinned=1", tc.swarm); err != nil {
			t.Fatal(err)
		}
		if err = store.Close(); err != nil {
			t.Fatal(err)
		}
		directory := filepath.Dir(filepath.Dir(path))
		_, err = migrateSessions(ctx, directory)
		if tc.team+tc.swarm > 1 {
			if err == nil {
				t.Fatal("conflicting modes accepted")
			}
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			var original int
			err = db.QueryRow("SELECT team_enabled+swarm FROM sessions JOIN session_options USING(singleton)").Scan(&original)
			db.Close()
			if err != nil || original != 2 {
				t.Fatal("failed migration changed original", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		catalog, err := OpenSessions(directory)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := catalog.Conversations(ctx, project)
		if err != nil || len(rows) != 1 || !rows[0].Pinned || rows[0].Summary != "Saved" {
			t.Fatal(rows, err)
		}
		reopened, err := catalog.Open(ctx, project, id)
		if err != nil {
			t.Fatal(err)
		}
		mode, err := reopened.ExecutionMode(ctx)
		reopened.Close()
		if err != nil || mode != tc.want {
			t.Fatal(mode, err)
		}
	}
}
