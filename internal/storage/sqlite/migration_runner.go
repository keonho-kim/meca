// Purpose: Upgrade saved session databases one transaction at a time after global state admission.
// Pattern: Versioned repository migration runner.
// Usage: Upgrade inspects then applies migrations through the new executable while holding exclusive state leases.
// Related: internal/storage/sqlite/migration_scan.go, internal/storage/sqlite/migration_steps.go.
package sqlite

import (
	"context"
	"errors"
	"fmt"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const firstMigratableSchema = 28

type MigrationSummary struct {
	Inspected int
	Migrated  int
}

// InspectSessions runs under the same exclusive state lease as ApplySessionMigrations.
func InspectSessions(ctx context.Context, directory string) (summary MigrationSummary, err error) {
	if err := ctx.Err(); err != nil {
		return summary, err
	}
	err = walkMigrationDatabases(ctx, directory, func(path, id string) error {
		if _, err := inspectMigrationDatabase(ctx, path, id, true); err != nil {
			return fault.New(diag.FailedPrecondition, diag.SqliteMigrationFileFailed, path, err)
		}
		summary.Inspected++
		return nil
	})
	return summary, errors.Join(ctx.Err(), err)
}

func ApplySessionMigrations(ctx context.Context, directory string, summary MigrationSummary) (MigrationSummary, error) {
	err := walkMigrationDatabases(ctx, directory, func(path, id string) error {
		changed, err := migrateDatabase(ctx, path, id)
		if changed {
			summary.Migrated++
		}
		if err != nil {
			return fault.New(diag.PersistenceFailed, diag.SqliteMigrationFileFailed, path, err)
		}
		return nil
	})
	return summary, errors.Join(ctx.Err(), err)
}

func inspectMigrationDatabase(ctx context.Context, path, id string, checkIntegrity bool) (version int, err error) {
	db, err := connect(ctx, path, true)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	if version < firstMigratableSchema || version > schemaVersion {
		return version, fault.New(diag.FailedPrecondition, diag.SqliteMigrationVersionUnsupported, version, schemaVersion)
	}
	for stepVersion := version; stepVersion < schemaVersion; stepVersion++ {
		if _, err := migrationAfter(stepVersion); err != nil {
			return version, err
		}
	}
	if _, err := parseConversation(db.QueryRowContext(ctx, `SELECT id,project_root,display_root,updated_at,
COALESCE(summary,'') FROM sessions WHERE singleton=1`), id); err != nil {
		return version, err
	}
	needsMigration := version < schemaVersion
	if version == schemaVersion {
		applied, _, err := appliedSchemaRevisions(ctx, db, "")
		if err != nil {
			return version, err
		}
		if err := validateAppliedRevisionObjects(ctx, db, "", applied); err != nil {
			return version, err
		}
		for _, revision := range requiredSchemaRevisions {
			if !applied[revision.id] {
				needsMigration = true
			}
		}
	}
	if checkIntegrity && needsMigration {
		var result string
		if err := db.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&result); err != nil {
			return version, err
		}
		if result != "ok" {
			return version, fault.New(diag.IntegrityFailed, diag.SqliteMigrationIntegrityFailed)
		}
	}
	return version, nil
}

func migrateDatabase(ctx context.Context, path, id string) (changed bool, err error) {
	// The first scan already checked the full B-tree. Recheck identity and
	// version without reading every page a second time before the write.
	version, err := inspectMigrationDatabase(ctx, path, id, false)
	if err != nil {
		return false, err
	}
	db, err := connect(ctx, path, false)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var current int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return false, err
	}
	if current != version {
		return false, fault.New(diag.Conflict, diag.SqliteMigrationVersionUnsupported, current, schemaVersion)
	}
	for current < schemaVersion {
		step, err := migrationAfter(current)
		if err != nil {
			return false, err
		}
		if err := step.apply(ctx, tx); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", step.to)); err != nil {
			return false, err
		}
		current = step.to
	}
	revised, err := applySchemaRevisions(ctx, tx)
	if err != nil {
		return false, err
	}
	if version == schemaVersion && !revised {
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err = connectLegacyTasks(ctx, tx, path, id); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
