// Purpose: Own the storage format and lifetime of a provisional shell capture.
// Pattern: Opaque journal attachment with a bounded staging area.
// Usage: The runtime closes the attachment after commit or failure.
// Related: internal/storage/sqlite/events.go, internal/storage/sqlite/stage.go.
package sqlite

import (
	"context"
	"encoding/hex"
	"io"
	"strconv"

	"github.com/keonho-kim/meca/internal/agent/model"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
)

type stagedCapture struct {
	*blockStage
	payload *preparedPayload
}

func (s *Store) PrepareCapture(ctx context.Context, write func(io.Writer) error) (io.Closer, error) {
	stage := &blockStage{lease: processmemory.NewPayloadLease()}
	blocks := &stagedBlocks{stage: stage}
	idx, err := s.codec.EncodeObject(ctx, model.MaxResponseBytes, write, blocks.put)
	if err != nil || idx.RawBytes == 0 {
		stage.Close()
		return nil, err
	}
	if err := stage.lease.Resize(stage.memory + len(idx.Blocks)*128 + 256); err != nil {
		stage.Close()
		return nil, err
	}
	value := storedValue{id: hex.EncodeToString(idx.Digest[:]), codec: blockedPayloadCodec, size: idx.RawBytes, body: idx.Marshal(), blocks: blocks}
	return &stagedCapture{stage, &preparedPayload{storedValue: value, digest: idx.Digest[:]}}, nil
}

func (p *journalEncoder) capture(c io.Closer, fields *detachedFields) error {
	staged, ok := c.(*stagedCapture)
	if !ok {
		return fault.Errorf(diag.RecordInvalidCapturedOutput)
	}
	fields.add(`["capture"]`, strconv.Itoa(len(p.referenced)), staged.payload.size)
	value := *staged.payload
	p.referenced = append(p.referenced, &value)
	return nil
}
