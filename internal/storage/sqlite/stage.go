// Purpose: Keep only a bounded prefix of compressed journal blocks in memory.
// Pattern: Commit-scoped append-only spill shared by prepared payloads.
// Usage: The transaction inserts the staged blocks in original order and closes on every exit.
// Related: internal/storage/sqlite/prepare.go, internal/storage/sqlite/capture.go.
package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/capacity"
	"github.com/keonho-kim/meca/internal/storage/content"
)

type blockStage struct {
	file   *os.File
	offset int64
	memory int
	lease  *processmemory.PayloadLease
}

func (s *blockStage) Close() error {
	if s.lease != nil {
		s.lease.Close()
	}
	if s.file != nil {
		return s.file.Close()
	}
	return nil
}

// One payload is encoded at a time. All its spilled blocks are consecutive.
type stagedBlocks struct {
	stage  *blockStage
	prefix [][]byte
	memory int
	start  int64
	sizes  []int
}

func (b *stagedBlocks) put(_ int, body []byte) error {
	s := b.stage
	next := s.memory + cap(body)
	if s.file == nil && next <= content.BlockThreshold && (s.lease == nil || s.lease.Resize(next) == nil) {
		s.memory = next
		b.memory += cap(body)
		b.prefix = append(b.prefix, body)
		return nil
	}
	if s.file == nil {
		if err := capacity.CheckFree(os.TempDir(), 1<<30+uint64(len(body))); err != nil {
			return err
		}
		f, err := os.CreateTemp("", "meca-journal-*")
		if err != nil {
			return err
		}
		// Never write sensitive content to a named temporary file.
		if err := os.Remove(f.Name()); err != nil {
			return errors.Join(err, f.Close())
		}
		s.file = f
	}
	if len(b.sizes) == 0 {
		b.start = s.offset
	}
	if _, err := s.file.Write(body); err != nil {
		return err
	}
	s.offset += int64(len(body))
	b.sizes = append(b.sizes, len(body))
	return nil
}

func (b *stagedBlocks) write(ctx context.Context, tx *sql.Tx, id int64) error {
	if b == nil {
		return nil
	}
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO payload_blocks(payload_id,ordinal,body) VALUES(?,?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, block := range b.prefix {
		if _, err := stmt.ExecContext(ctx, id, i, block); err != nil {
			return err
		}
	}
	if len(b.sizes) > 0 {
		buf := make([]byte, content.BlockBytes)
		offset := b.start
		for i, n := range b.sizes {
			if _, err := b.stage.file.ReadAt(buf[:n], offset); err != nil {
				return err
			}
			if _, err := stmt.ExecContext(ctx, id, len(b.prefix)+i, buf[:n]); err != nil {
				return err
			}
			offset += int64(n)
		}
	}
	return nil
}

func (p *journalEncoder) encodePayloadValue(id string, raw, digest []byte) (storedValue, error) {
	if len(raw) < content.BlockThreshold {
		return p.store.encodeValue(id, raw)
	}
	blocks := &stagedBlocks{stage: p.stage}
	index, err := p.store.codec.WriteBlocks(p.ctx, bytes.NewReader(raw), len(raw), digest, blocks.put)
	if err != nil {
		return storedValue{}, err
	}
	return storedValue{id: id, size: len(raw), codec: blockedPayloadCodec, body: index.Marshal(), blocks: blocks}, nil
}
