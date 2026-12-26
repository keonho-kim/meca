// Purpose: Pack command JSON and quoted text into verified payload blocks without an original-sized buffer.
// Pattern: Single-use bounded writer with provisional blocks.
// Usage: SQLite prepares a capture and publishes its index only after the entire stream validates.
// Related: internal/storage/content/block_writer.go, internal/storage/sqlite/capture.go.
package content

import (
	"context"
	"crypto/sha256"
	"encoding/json/jsontext"
	"hash"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type objectWriter struct {
	blockWriter
	ctx    context.Context
	max    int
	syntax rawJSONSyntax
}

type blockWriter struct {
	codec   *Codec
	digest  hash.Hash
	decoder *blockText
	index   BlockIndex
	scratch []byte
	put     func(int, []byte) error
}

func (c *Codec) EncodeObject(ctx context.Context, maximum int, write func(io.Writer) error, put func(int, []byte) error) (BlockIndex, error) {
	w := &objectWriter{
		blockWriter: blockWriter{codec: c, digest: sha256.New(), put: put},
		ctx:         ctx, max: min(maximum, MaxBytes),
	}
	if err := write(w); err != nil {
		return BlockIndex{}, err
	}
	if w.index.RawBytes == 0 {
		return BlockIndex{}, nil
	}
	if !w.syntax.complete() {
		return BlockIndex{}, fault.Errorf(diag.RecordInvalidCapturedOutput)
	}
	if err := w.flush(len(w.scratch)); err != nil {
		return BlockIndex{}, err
	}
	w.digest.Sum(w.index.Digest[:0])
	w.index.TextBytes = w.index.RawBytes
	w.index.TrimEnd = w.index.RawBytes
	return w.index, nil
}

func (w *objectWriter) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if len(data) > w.max-w.index.RawBytes || w.index.RawBytes == 0 && data[0] != '{' || !w.syntax.write(data) {
		return 0, fault.Errorf(diag.RecordInvalidCapturedOutput)
	}
	return w.append(data)
}

func (w *blockWriter) append(data []byte) (int, error) {
	w.digest.Write(data)
	if w.scratch == nil {
		w.scratch = make([]byte, 0, BlockBytes)
	}
	total := len(data)
	for len(data) > 0 {
		n := min(len(data), BlockBytes-len(w.scratch))
		w.scratch = append(w.scratch, data[:n]...)
		data = data[n:]
		w.index.RawBytes += n
		if len(w.scratch) == BlockBytes {
			end := BlockBytes
			if w.scratch[end-1] >= utf8.RuneSelf {
				_, n := utf8.DecodeLastRune(w.scratch)
				if n == 1 {
					end--
					for end > 0 && !utf8.RuneStart(w.scratch[end]) {
						end--
					}
				}
			}
			if w.decoder != nil {
				end = JSONStringChunkEnd(w.scratch, end)
			}
			if err := w.flush(end); err != nil {
				return total - len(data), err
			}
		}
	}
	return total, nil
}

func (w *blockWriter) flush(n int) error {
	if n == 0 && len(w.scratch) == 0 {
		return nil
	}
	piece := w.scratch[:n]
	if n == 0 || !utf8.Valid(piece) {
		return fault.Errorf(diag.RecordInvalidCapturedOutput)
	}
	block, packed, err := w.codec.encodeBlock(piece)
	if err != nil {
		return err
	}
	block.RawStart = w.index.RawBytes - len(w.scratch)
	block.TextStart, block.TextBytes = w.index.TextBytes, n
	if w.decoder != nil {
		text, err := w.decoder.decode(piece, true)
		if err != nil {
			return err
		}
		block.TextBytes = len(text)
	}
	if err := w.put(len(w.index.Blocks), packed); err != nil {
		return err
	}
	w.index.TextBytes += block.TextBytes
	w.index.Blocks = append(w.index.Blocks, block)

	w.scratch = w.scratch[:copy(w.scratch, w.scratch[n:])]
	return nil
}

// WriteText uses the same escaping as small detached fields. A nil sink
// only measures the string representation of an existing JSON payload.
func (c *Codec) WriteText(ctx context.Context, text string, put func(int, []byte) error) (BlockIndex, error) {
	w := blockWriter{codec: c, put: put, index: BlockIndex{String: true}}
	if put != nil {
		w.decoder = new(blockText)
		w.digest = sha256.New()
		w.digest.Write([]byte{'"'})
		w.index.TrimStart = len(text) - len(strings.TrimLeftFunc(text, unicode.IsSpace))
		w.index.TrimEnd = max(w.index.TrimStart, len(strings.TrimRightFunc(text, unicode.IsSpace)))
	}
	buf := make([]byte, 0, BlockBytes+2)
	for len(text) > 0 {
		if err := ctx.Err(); err != nil {
			return BlockIndex{}, err
		}
		end := min(len(text), BlockBytes)
		for end < len(text) && !utf8.RuneStart(text[end]) {
			end++
		}
		buf, _ = jsontext.AppendQuote(buf[:0], text[:end])
		if put == nil {
			w.index.RawBytes += len(buf) - 2
		} else if err := ctx.Err(); err != nil {
			return BlockIndex{}, err
		} else if len(buf) > MaxBytes-w.index.RawBytes {
			return BlockIndex{}, fault.Errorf(diag.ModelMessageExceedsSizeLimits)
		} else if _, err := w.append(buf[1 : len(buf)-1]); err != nil {
			return BlockIndex{}, err
		}
		text = text[end:]
	}
	if put != nil {
		if err := w.flush(len(w.scratch)); err != nil {
			return BlockIndex{}, err
		}
		w.digest.Write([]byte{'"'})
		w.digest.Sum(w.index.Digest[:0])
	}
	w.index.RawBytes += 2
	return w.index, nil
}
