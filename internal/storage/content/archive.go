// Purpose: Compress and verify indexed byte blocks under caller-owned disk and file lifetimes.
// Pattern: Indexed chunk archive with a shared physical byte budget.
// Usage: API and TUI original documents write once and read only intersecting blocks.
// Related: internal/storage/content/compression.go, internal/storage/content/document.go.
package content

import (
	"io"
	"os"
	"sync"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type BlockBudget struct {
	mu      sync.Mutex
	used    int64
	maximum int64
}
type chunkLocation struct {
	offset             int64
	bytes, codec, size int
	digest             string
}
type blockArchive struct {
	file            *os.File
	codec           Codec
	buffer          []byte
	packed, decoded []byte
	index           []chunkLocation
	physical        int64
	budget          *BlockBudget
	maximum         int64
}

func (a *blockArchive) Write(body []byte) (int, error) {
	total := len(body)
	for len(body) > 0 {
		n := min(BlockBytes-len(a.buffer), len(body))
		a.buffer = append(a.buffer, body[:n]...)
		body = body[n:]
		if len(a.buffer) == BlockBytes {
			if err := a.Finish(); err != nil {
				return total - len(body), err
			}
		}
	}
	return total, nil
}
func (a *blockArchive) Finish() error {
	if len(a.buffer) == 0 {
		return nil
	}
	packed, err := a.codec.Encode(a.buffer)
	codec := 2
	if len(a.buffer) < 1024 || len(packed) >= len(a.buffer) {
		codec = 0
		packed = a.buffer
	}
	if err != nil {
		return err
	}
	if a.physical+int64(len(packed)) > a.maximum {
		return faults.New(diagcatalog.ResourceExhausted, diagcatalog.DetailSpoolBudget)
	}
	if a.budget != nil {
		a.budget.mu.Lock()
		if a.budget.used+int64(len(packed)) > a.budget.maximum {
			a.budget.mu.Unlock()
			return faults.New(diagcatalog.ResourceExhausted, diagcatalog.DetailSpoolBudget)
		}
		a.budget.used += int64(len(packed))
		a.budget.mu.Unlock()
	}
	location := chunkLocation{offset: a.physical, bytes: len(packed), codec: codec, size: len(a.buffer), digest: ID(a.buffer)}
	a.physical += int64(len(packed))
	if n, err := a.file.Write(packed); err != nil {
		return err
	} else if n != len(packed) {
		return io.ErrShortWrite
	}
	a.index = append(a.index, location)
	a.buffer = a.buffer[:0]
	return nil
}
func (a *blockArchive) ReadAt(body []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, faults.New(diagcatalog.InvalidArgument, diagcatalog.DetailDetailOffsetMustBeNonnegativeAndLimit)
	}
	written := 0
	for len(body) > 0 {
		block := int(offset / BlockBytes)
		if block >= len(a.index) {
			return written, io.EOF
		}
		location := a.index[block]
		if cap(a.packed) < location.bytes {
			a.packed = make([]byte, location.bytes)
		} else {
			a.packed = a.packed[:location.bytes]
		}
		if _, err := a.file.ReadAt(a.packed, location.offset); err != nil {
			return written, err
		}
		raw, err := a.codec.DecodeBlock(location.codec, location.size, location.digest, a.packed, a.decoded)
		if err != nil {
			return written, err
		}
		a.decoded = raw
		n := copy(body, raw[offset%BlockBytes:])
		written += n
		offset += int64(n)
		body = body[n:]
	}
	return written, nil
}
func (a *blockArchive) Close() {
	_ = a.codec.Close()
	if a.budget != nil {
		a.budget.mu.Lock()
		a.budget.used -= a.physical
		a.budget.mu.Unlock()
	}
	a.physical = 0
	a.buffer = nil
	a.packed, a.decoded = nil, nil
	a.index = nil
}

// NewBlockBudget bounds physical compressed storage across documents sharing an owner.
func NewBlockBudget(maximum int64) *BlockBudget { return &BlockBudget{maximum: maximum} }
func (b *BlockBudget) Used() int64              { b.mu.Lock(); defer b.mu.Unlock(); return b.used }
