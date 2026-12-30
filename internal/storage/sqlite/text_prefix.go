// Purpose: Read authenticated text previews without restoring an entire compressed string.
// Pattern: SQLite adapter for bounded content decoding.
// Usage: TimelineSummaries reserves visible bytes and a scoped decoder budget before streaming payloads.
// Related: internal/storage/content/prefix_reader.go, internal/storage/sqlite/read_budget.go.
package sqlite

import (
	"context"
	"encoding/hex"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/content"
)

func (s *Store) readTextPrefix(ctx context.Context, id string, budget *readBudget, limit int) (string, bool, error) {
	id, quoted := content.Reference(id)
	var value admittedPayload
	var stored int
	err := s.db.QueryRowContext(ctx, "SELECT codec,raw_bytes,length(body),digest FROM payloads WHERE id=?", id).Scan(&value.codec, &value.size, &stored, &value.digest)
	if err != nil {
		return "", false, err
	}
	if value.codec == blockedPayloadCodec {
		return s.blockTextPrefix(ctx, id, budget, limit, quoted)
	}
	if value.codec == 3 || value.codec == composedPayloadCodec {
		value, err = s.admitPayload(ctx, id, budget)
		if err != nil {
			return "", false, err
		}
		raw, err := s.restorePayload(ctx, value.codec, value.size, value.digest, value.body)
		if err != nil {
			return "", false, err
		}
		if quoted {
			return s.codec.RawTextPrefix(ctx, 0, value.size, hex.EncodeToString(value.digest), raw, limit)
		}
		return content.StringPrefix(raw, limit)
	}
	// Encoded text cannot decode to more bytes than its authenticated raw size.
	// Small prefixes must not reserve the caller's entire remaining window.
	limit = min(limit, value.size)
	if !budget.previewScratch {
		budget.scratch = content.PreviewScratchBytes
		budget.previewScratch = true
	}
	// The validator may retain six encoded bytes per visible byte (\u0000).
	// Charge its actual raw-size bound, rather than assuming an ASCII prefix.
	if err := budget.take(min(value.size, 6*limit+16)); err != nil {
		return "", false, err
	}
	reader := &payloadChunks{ctx: ctx, db: s.db, id: id, size: stored}
	memory := processmemory.NewPayloadLease()
	defer memory.Close()
	return content.StreamTextPrefix(ctx, value.codec, value.size, hex.EncodeToString(value.digest), reader, limit, quoted, memory.Resize)
}
