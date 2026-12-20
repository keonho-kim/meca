// Purpose: Persist and restore independently verified large-payload blocks within their owning database.
// Pattern: SQLite adapter over the content block format.
// Usage: Prepared writes, migrations, selective reads and complete restoration share this boundary.
// Related: internal/storage/content/block_index.go, internal/storage/sqlite/prepared_payload.go.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/storage/content"
)

const blockedPayloadCodec = 6

const payloadBlocksTableV29 = `CREATE TABLE payload_blocks (
 payload_id INTEGER NOT NULL REFERENCES payloads(id),
 ordinal INTEGER NOT NULL CHECK(ordinal>=0),
 body BLOB NOT NULL,
 PRIMARY KEY(payload_id,ordinal)
) WITHOUT ROWID;`

type blockPayload struct {
	identity [32]byte
	store    *Store
	id       int64
	index    content.BlockIndex
	loaded   [2]struct {
		ordinal int
		body    []byte
		packed  blockBuffer
	}
	next int
}

func (s *Store) openBlocks(ctx context.Context, size int, digest, body []byte) (*blockPayload, error) {
	index, err := content.ParseBlockIndex(body, size, digest)
	if err != nil {
		return nil, err
	}
	var id int64
	if err := s.db.QueryRowContext(ctx, "SELECT id FROM payloads WHERE digest=? AND codec=? AND raw_bytes=? AND body=?", digest, blockedPayloadCodec, size, body).Scan(&id); err != nil {
		return nil, err
	}
	p := &blockPayload{store: s, id: id, index: index}
	copy(p.identity[:], body[len(body)-len(p.identity):])
	return p, nil
}

func (p *blockPayload) load(ctx context.Context, ordinal int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, entry := range p.loaded {
		if entry.body != nil && entry.ordinal == ordinal {
			return entry.body, nil
		}
	}
	b := p.index.Blocks[ordinal]
	entry := &p.loaded[p.next%len(p.loaded)]
	entry.ordinal = -1
	if err := p.store.db.QueryRowContext(ctx, "SELECT CASE WHEN length(body)=? THEN body END FROM payload_blocks WHERE payload_id=? AND ordinal=?", b.StoredBytes, p.id, ordinal).Scan(&entry.packed); err != nil {
		return nil, err
	}
	raw, err := p.store.codec.DecodeBlock(b.Codec, b.RawBytes, b.ID(), entry.packed, entry.body)
	if err != nil {
		return nil, err
	}
	p.next++
	entry.ordinal, entry.body = ordinal, raw
	return raw, nil
}

type blockBuffer []byte

func (b *blockBuffer) Scan(value any) error {
	body, ok := value.([]byte)
	if !ok {
		return fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
	}
	*b = append((*b)[:0], body...)
	return nil
}

func (p *blockPayload) readAt(ctx context.Context, out []byte, offset int64, raw bool) (int, error) {
	return p.index.ReadAt(out, offset, raw, func(i int) ([]byte, error) { return p.load(ctx, i) })
}

func (s *Store) restoreBlocks(ctx context.Context, size int, digest, body []byte) (json.RawMessage, error) {
	p, err := s.openBlocks(ctx, size, digest, body)
	if err != nil {
		return nil, err
	}
	result := make([]byte, 0, size)
	if err := p.stream(ctx, true, func(body []byte) error { result = append(result, body...); return nil }); err != nil {
		return nil, err
	}
	return json.RawMessage(result), nil
}

// blockReader retains at most one decoded block and supplies exact original JSON bytes.
type blockReader struct {
	payload *blockPayload
	ctx     context.Context
	offset  int64
}

func (r *blockReader) Read(out []byte) (int, error) {
	n, err := r.payload.readAt(r.ctx, out, r.offset, true)
	r.offset += int64(n)
	return n, err
}

func (s *Store) blockMetadata(ctx context.Context, id string, reserve func(int) error) (*blockPayload, error) {
	var size, stored int
	var digest, body []byte
	if err := s.db.QueryRowContext(ctx, "SELECT raw_bytes,length(body),digest FROM payloads WHERE id=? AND codec=?", id, blockedPayloadCodec).Scan(&size, &stored, &digest); err != nil {
		return nil, err
	}
	if stored > 1<<20 || stored < 1 {
		return nil, fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
	}
	if reserve != nil {
		if err := reserve(3*stored + 10*content.BlockBytes); err != nil {
			return nil, err
		}
	}
	if err := s.db.QueryRowContext(ctx, "SELECT body FROM payloads WHERE id=? AND codec=? AND raw_bytes=? AND digest=? AND length(body)=?", id, blockedPayloadCodec, size, digest, stored).Scan(&body); err != nil {
		return nil, err
	}
	p, err := s.openBlocks(ctx, size, digest, body)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func readBlockManifest(ctx context.Context, tx *sql.Tx, id int64, size int, digest []byte, body []byte) error {
	index, err := content.ParseBlockIndex(body, size, digest)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT ordinal,length(body) FROM payload_blocks WHERE payload_id=? ORDER BY ordinal", id)
	if err != nil {
		return err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var ordinal, stored int
		if err := rows.Scan(&ordinal, &stored); err != nil {
			return err
		}
		if ordinal != count || count >= len(index.Blocks) || stored != index.Blocks[count].StoredBytes {
			return fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if count != len(index.Blocks) {
		return io.ErrUnexpectedEOF
	}
	return nil
}
