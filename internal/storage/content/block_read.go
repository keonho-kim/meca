// Purpose: Read selected raw or decoded text blocks without retaining the rest of an original.
// Pattern: Immutable indexed range reader.
// Usage: SQLite supplies a verified block loader; memory and presentation readers select byte ranges.
// Related: internal/storage/content/block_index.go, internal/storage/sqlite/payload_blocks.go.
package content

import (
	"bytes"
	"crypto/sha256"
	"io"
	"sort"
	"unicode/utf8"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// Stream lends each piece to emit until it returns. Results are provisional
// until complete original length, JSON and digest verification.
func (index BlockIndex) Stream(raw bool, load func(int) ([]byte, error), emit func([]byte) error) error {
	digest := sha256.New()
	var syntax rawJSONSyntax
	var decoder blockText
	publish := func(body []byte) error {
		for len(body) > 0 {
			end := min(len(body), 32<<10)
			for end < len(body) && !utf8.RuneStart(body[end]) {
				end--
			}
			if err := emit(body[:end]); err != nil {
				return err
			}
			body = body[end:]
		}
		return nil
	}
	quote := func() error {
		q := []byte{'"'}
		_, _ = digest.Write(q)
		if raw {
			return publish(q)
		}
		return nil
	}
	if index.String {
		if err := quote(); err != nil {
			return err
		}
	}
	for i, b := range index.Blocks {
		body, err := load(i)
		if err != nil {
			return err
		}
		if len(body) != b.RawBytes {
			return fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
		}
		_, _ = digest.Write(body)
		if !index.String && !syntax.write(body) {
			return fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
		}
		if !raw || index.String {
			text, err := decoder.decode(body, index.String)
			if err != nil {
				return err
			}
			if len(text) != b.TextBytes {
				return fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
			}
			if !raw {
				body = text
			}
		}
		if err := publish(body); err != nil {
			return err
		}
	}
	if index.String {
		if err := quote(); err != nil {
			return err
		}
	}
	if !index.String && !syntax.complete() || !bytes.Equal(digest.Sum(nil), index.Digest[:]) {
		return fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
	}
	return nil
}

func (index BlockIndex) ReadAt(output []byte, offset int64, raw bool, load func(int) ([]byte, error)) (int, error) {
	if offset < 0 {
		return 0, fault.Errorf(diag.ContentInvalidStoredTextLengthOrPreviewLimit)
	}
	maximum := index.TextBytes
	if raw {
		maximum = index.RawBytes
	}
	if len(output) == 0 {
		return 0, nil
	}
	written := 0
	var decoder blockText
	block := -1
	for len(output) > 0 && offset < int64(maximum) {
		at := int(offset)
		if raw && index.String {
			if at == 0 || at == maximum-1 {
				output[0] = '"'
				output = output[1:]
				written++
				offset++
				continue
			}
			at--
		}
		// Resolve the first byte once. The verified index is contiguous, so
		// every later piece follows in order, skipping empty decoded blocks.
		if block < 0 {
			block = sort.Search(len(index.Blocks), func(i int) bool {
				b := index.Blocks[i]
				if raw {
					return b.RawStart+b.RawBytes > at
				}
				return b.TextStart+b.TextBytes > at
			})
		}
		for !raw && block < len(index.Blocks) && index.Blocks[block].TextBytes == 0 {
			block++
		}
		if block == len(index.Blocks) {
			return written, io.ErrUnexpectedEOF
		}
		body, err := load(block)
		if err != nil {
			return written, err
		}
		b := index.Blocks[block]
		start, size := b.RawStart, b.RawBytes
		if !raw {
			body, err = decoder.decode(body, index.String)
			if err != nil {
				return written, err
			}
			start, size = b.TextStart, b.TextBytes
		}
		if len(body) != size || at < start || at-start >= size {
			return written, fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
		}
		n := copy(output, body[at-start:])
		written += n
		offset += int64(n)
		output = output[n:]
		block++
	}
	if len(output) > 0 {
		return written, io.EOF
	}
	return written, nil
}
