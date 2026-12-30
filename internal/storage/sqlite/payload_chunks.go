// Purpose: Stream stored bytes in bounded reads for decoding, composition and migration.
// Pattern: An io.Reader over either the session database or a migration transaction.
// Usage: The caller supplies the stored size and the SQL identifier in its native form.
// Related: internal/storage/sqlite/migration_blocks.go, internal/storage/sqlite/text_prefix.go.
package sqlite

import (
	"context"
	"database/sql"
	"io"
)

type payloadLookup interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type payloadChunks struct {
	ctx          context.Context
	db           payloadLookup
	id           any // Database row number or its decimal content reference.
	size, offset int
	buffer       []byte
}

func (r *payloadChunks) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if len(r.buffer) == 0 {
		if r.offset >= r.size {
			return 0, io.EOF
		}
		if err := r.db.QueryRowContext(r.ctx, "SELECT substr(body,?,?) FROM payloads WHERE id=?", r.offset+1, min(64<<10, r.size-r.offset), r.id).Scan(&r.buffer); err != nil {
			return 0, err
		}
		if len(r.buffer) == 0 {
			return 0, io.ErrUnexpectedEOF
		}
		r.offset += len(r.buffer)
	}
	n := copy(p, r.buffer)
	r.buffer = r.buffer[n:]
	return n, nil
}
