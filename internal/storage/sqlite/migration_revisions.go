// Purpose: Identify applied schema-29 additions without changing SQLite's compatibility version.
// Pattern: Explicit revision ledger.
// Usage: Creation records current revisions; upgrade applies missing ones; ordinary opens require them.
// Related: internal/storage/sqlite/migration_runner.go, internal/storage/sqlite/migration_steps.go.
package sqlite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"strings"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type schemaRevision struct {
	id       string
	objects  []string
	checksum [sha256.Size]byte
	apply    func(context.Context, *sql.Tx) error
}

var requiredSchemaRevisions = []schemaRevision{{
	id: "29.visible_timeline", objects: []string{"visible_timeline"},
	checksum: sha256.Sum256([]byte(visibleTimelineTableV29 + visibleMessageBackfillV29 + visibleEventBackfillV29 + strings.Join(visibleEventKindsV29[:], ","))),
	apply:    migrateVisibleTimeline,
}, {
	id: "29.payload_blocks", objects: []string{"payload_blocks"},
	checksum: sha256.Sum256([]byte(payloadBlocksTableV29 + "block-format-1")),
	apply:    migratePayloadBlocks,
}, {
	id:       "29.unattended_execution",
	checksum: sha256.Sum256([]byte("DROP TABLE IF EXISTS context_releases")),
	apply: func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS context_releases")
		return err
	},
}, {
	id: "29.swarm", objects: []string{"swarm_jobs", "session_options"},
	checksum: sha256.Sum256([]byte(swarmTable)),
	apply:    func(ctx context.Context, tx *sql.Tx) error { _, err := tx.ExecContext(ctx, swarmTable); return err },
}, {
	id: "29.execution_mode", checksum: sha256.Sum256([]byte(migrateExecutionMode)),
	apply: func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, migrateExecutionMode)
		return err
	},
}, {
	id: "29.usage_coverage", checksum: sha256.Sum256([]byte(costCoverage)),
	apply: func(ctx context.Context, tx *sql.Tx) error { _, err := tx.ExecContext(ctx, costCoverage); return err },
}, {
	id: "29.swarm_costs", checksum: sha256.Sum256([]byte(swarmCosts)),
	apply: func(ctx context.Context, tx *sql.Tx) error { _, err := tx.ExecContext(ctx, swarmCosts); return err },
}, {
	id: "29.agent_board", objects: []string{"board_agents", "board_posts"},
	checksum: sha256.Sum256([]byte(boardSchema)),
	apply:    func(ctx context.Context, tx *sql.Tx) error { _, err := tx.ExecContext(ctx, boardSchema); return err },
}, {
	id: "29.channel", objects: []string{"channel_delivery", "channel_cursor"},
	checksum: sha256.Sum256([]byte(channelSchema)),
	apply:    func(ctx context.Context, tx *sql.Tx) error { _, err := tx.ExecContext(ctx, channelSchema); return err },
}, {
	id: "29.task_resume", objects: []string{"swarm_tasks", "board_grants"},
	checksum: sha256.Sum256([]byte(taskSchema)),
	apply:    func(ctx context.Context, tx *sql.Tx) error { _, err := tx.ExecContext(ctx, taskSchema); return err },
}, {
	id: "29.task_graph", checksum: sha256.Sum256([]byte(planSchema)),
	apply: func(ctx context.Context, tx *sql.Tx) error { _, err := tx.ExecContext(ctx, planSchema); return err },
}, {
	id: "29.task_lifecycle", objects: []string{"task_predecessor"}, checksum: sha256.Sum256([]byte(lifecycleSchema)),
	apply: func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, lifecycleSchema)
		return err
	},
}, {
	id: "29.continuity", objects: []string{"board_by_branch", "channel_grants"}, checksum: sha256.Sum256([]byte(continuitySchema)),
	apply: func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, continuitySchema)
		return err
	},
}}

type revisionReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func appliedSchemaRevisions(ctx context.Context, db revisionReader, prefix string) (map[string]bool, bool, error) {
	var exists int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+prefix+"sqlite_master WHERE type='table' AND name='schema_revisions'").Scan(&exists); err != nil {
		return nil, false, err
	}
	if exists == 0 {
		return nil, false, nil
	}
	rows, err := db.QueryContext(ctx, "SELECT revision,checksum FROM "+prefix+"schema_revisions")
	if err != nil {
		return nil, true, err
	}
	defer rows.Close()
	applied := make(map[string]bool, len(requiredSchemaRevisions))
	for rows.Next() {
		var id string
		var digest []byte
		if err := rows.Scan(&id, &digest); err != nil {
			return nil, true, err
		}
		known := false
		for _, revision := range requiredSchemaRevisions {
			if revision.id == id && bytes.Equal(revision.checksum[:], digest) {
				known = true
				break
			}
		}
		if !known {
			return nil, true, fault.New(diag.FailedPrecondition, diag.SqliteMigrationRevisionInvalid, id)
		}
		applied[id] = true
	}
	return applied, true, rows.Err()
}

func checkSchemaRevisions(ctx context.Context, db revisionReader, prefix string) error {
	applied, exists, err := appliedSchemaRevisions(ctx, db, prefix)
	if err != nil {
		return err
	}
	if !exists {
		return fault.New(diag.FailedPrecondition, diag.SqliteMigrationRevisionRequired)
	}
	for _, revision := range requiredSchemaRevisions {
		if !applied[revision.id] {
			return fault.New(diag.FailedPrecondition, diag.SqliteMigrationRevisionRequired)
		}
	}
	return validateAppliedRevisionObjects(ctx, db, prefix, applied)
}

func validateAppliedRevisionObjects(ctx context.Context, db revisionReader, prefix string, applied map[string]bool) error {
	for _, revision := range requiredSchemaRevisions {
		if !applied[revision.id] {
			continue
		}
		for _, name := range revision.objects {
			var present int
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+prefix+"sqlite_master WHERE name=?", name).Scan(&present); err != nil {
				return err
			}
			if present != 1 {
				return fault.New(diag.IntegrityFailed, diag.SqliteMigrationRevisionRequired)
			}
		}
	}
	return nil
}

func recordSchemaRevisions(ctx context.Context, tx *sql.Tx) error {
	for _, revision := range requiredSchemaRevisions {
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_revisions(revision,checksum) VALUES(?,?)", revision.id, revision.checksum[:]); err != nil {
			return err
		}
	}
	return nil
}

func applySchemaRevisions(ctx context.Context, tx *sql.Tx) (bool, error) {
	applied, exists, err := appliedSchemaRevisions(ctx, tx, "")
	if err != nil {
		return false, err
	}
	changed := false
	if !exists {
		if _, err := tx.ExecContext(ctx, schemaRevisionTableV29); err != nil {
			return false, err
		}
		changed = true
	}
	for _, revision := range requiredSchemaRevisions {
		if applied[revision.id] {
			continue
		}
		if err := revision.apply(ctx, tx); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_revisions(revision,checksum) VALUES(?,?)", revision.id, revision.checksum[:]); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}
