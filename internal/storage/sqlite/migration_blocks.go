// Purpose: Upgrade existing independent large originals to the current indexed block format atomically.
// Pattern: Explicit schema revision inside the upgrade transaction.
// Usage: meca upgrade applies this revision; ordinary database opens never rewrite originals.
// Related: internal/storage/sqlite/migration_revisions.go, internal/storage/sqlite/payload_blocks.go.
package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/content"
)

func migratePayloadBlocks(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, payloadBlocksTableV29); err != nil {
		return err
	}
	var codec content.Codec
	defer codec.Close()
	var after int64
	for {
		var id int64
		var kind, size, stored int
		var digest []byte
		err := tx.QueryRowContext(ctx, "SELECT id,codec,raw_bytes,length(body),digest FROM payloads WHERE id>? AND raw_bytes>=? AND codec IN (0,1,2) ORDER BY id LIMIT 1", after, content.BlockThreshold).Scan(&id, &kind, &size, &stored, &digest)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := migrateBlockedPayload(ctx, tx, &codec, id, kind, size, stored, digest); err != nil {
			return err
		}
		after = id
	}
}

func migrateBlockedPayload(ctx context.Context, tx *sql.Tx, codec *content.Codec, id int64, kind, size, stored int, digest []byte) (err error) {
	workspace := processmemory.NewPayloadLease()
	defer workspace.Close()
	if err := workspace.Resize(2 << 20); err != nil {
		return err
	}
	decoderMemory := processmemory.NewPayloadLease()
	defer decoderMemory.Close()
	reader := &payloadChunks{ctx: ctx, db: tx, id: id, size: stored}
	decoded, closeDecoded, err := content.OpenDecodedPayload(kind, size, reader, decoderMemory.Resize)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeDecoded()) }()
	statement, err := tx.PrepareContext(ctx, "INSERT INTO payload_blocks(payload_id,ordinal,body) VALUES(?,?,?)")
	if err != nil {
		return err
	}
	defer statement.Close()
	index, err := codec.WriteBlocks(ctx, decoded, size, digest, func(ordinal int, body []byte) error {
		_, err := statement.ExecContext(ctx, id, ordinal, body)
		return err
	})
	if err != nil {
		return err
	}
	manifest := index.Marshal()
	if _, err := tx.ExecContext(ctx, "UPDATE payloads SET codec=?,body=? WHERE id=?", blockedPayloadCodec, manifest, id); err != nil {
		return err
	}
	return readBlockManifest(ctx, tx, id, size, digest, manifest)
}
