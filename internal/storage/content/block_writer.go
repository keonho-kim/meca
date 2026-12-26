// Purpose: Verify and encode one original stream with bounded scratch and immediate block delivery.
// Pattern: Streaming content transformation with provisional output until success.
// Usage: Journal preparation collects encoded blocks; explicit migrations write them directly inside a transaction.
// Related: internal/storage/content/block_index.go, internal/storage/content/block_encode.go, internal/storage/sqlite/migration_blocks.go.
package content

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"unicode"
	"unicode/utf8"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// WriteBlocks outputs provisional blocks: the caller must discard them when verification fails.
func (c *Codec) WriteBlocks(ctx context.Context, source io.Reader, size int, expected []byte, put func(int, []byte) error) (BlockIndex, error) {
	invalid := func() (BlockIndex, error) {
		return BlockIndex{}, fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
	}
	if size < 1 || size > MaxBytes || len(expected) != sha256.Size || put == nil {
		return invalid()
	}
	reader := bufio.NewReaderSize(io.LimitReader(source, int64(size)+1), BlockBytes+32)
	first, err := reader.Peek(1)
	if err != nil {
		return BlockIndex{}, err
	}
	index := BlockIndex{RawBytes: size, String: first[0] == '"'}
	copy(index.Digest[:], expected)
	digest := sha256.New()
	var syntax rawJSONSyntax
	var decoder blockText
	accept := func(piece []byte) bool { _, _ = digest.Write(piece); return index.String || syntax.write(piece) }
	remaining := size
	if index.String {
		if size < 3 {
			return invalid()
		}
		_, _ = reader.Discard(1)
		if !accept([]byte{'"'}) {
			return invalid()
		}
		remaining -= 2
	}
	rawStart := 0
	started := false
	for remaining > 0 {
		if err := ctx.Err(); err != nil {
			return BlockIndex{}, err
		}
		piece, err := reader.Peek(min(remaining, BlockBytes+16))
		if err != nil {
			return BlockIndex{}, err
		}
		end := min(remaining, BlockBytes)
		if index.String {
			end = JSONStringChunkEnd(piece, end)
		} else {
			for end < len(piece) && !utf8.RuneStart(piece[end]) {
				end--
			}
		}
		if end == 0 {
			return invalid()
		}
		piece = piece[:end]
		if !utf8.Valid(piece) || !accept(piece) {
			return invalid()
		}
		text, err := decoder.decode(piece, index.String)
		if err != nil {
			return BlockIndex{}, err
		}
		if !started {
			prefix := len(text) - len(bytes.TrimLeftFunc(text, unicode.IsSpace))
			index.TrimStart += prefix
			started = prefix < len(text)
		}
		if trimmed := bytes.TrimRightFunc(text, unicode.IsSpace); len(trimmed) > 0 {
			index.TrimEnd = index.TextBytes + len(trimmed)
		}
		block, packed, err := c.encodeBlock(piece)
		if err != nil {
			return BlockIndex{}, err
		}
		block.RawStart, block.TextStart, block.TextBytes = rawStart, index.TextBytes, len(text)
		if err := put(len(index.Blocks), packed); err != nil {
			return BlockIndex{}, err
		}
		index.Blocks = append(index.Blocks, block)
		index.TextBytes += len(text)
		rawStart += len(piece)
		remaining -= len(piece)
		if _, err := reader.Discard(len(piece)); err != nil {
			return BlockIndex{}, err
		}
	}
	if index.String {
		last, err := reader.ReadByte()
		if err != nil {
			return BlockIndex{}, err
		}
		if last != '"' || !accept([]byte{last}) {
			return invalid()
		}
	}
	if _, err := reader.ReadByte(); err != io.EOF {
		return invalid()
	}
	if !index.String && !syntax.complete() || !bytes.Equal(digest.Sum(nil), expected) {
		return invalid()
	}
	if !started {
		index.TrimEnd = index.TrimStart
	}
	return index, nil
}

func (c *Codec) encodeBlock(piece []byte) (Block, []byte, error) {
	packed, err := c.Encode(piece)
	if err != nil {
		return Block{}, nil, err
	}
	codec := 2
	if len(piece) < 1024 || len(packed) >= len(piece) {
		packed, codec = bytes.Clone(piece), 0
	}
	return Block{RawBytes: len(piece), StoredBytes: len(packed), Codec: codec, Digest: sha256.Sum256(piece)}, packed, nil
}
