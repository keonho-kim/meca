// Purpose: Verify a stored text payload while delivering decoded pieces with bounded scratch.
// Pattern: Streaming content codec.
// Usage: SQLite memory reads keep callbacks provisional until StreamText returns successfully.
// Related: internal/storage/content/prefix_stream.go, internal/storage/sqlite/text_prefix.go.
package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const streamTextScratch = 128 << 10

type textStreamParser interface {
	write([]byte, func([]byte) error) error
	finish(func([]byte) error) error
}

// StreamText emits provisional pieces. Callers must discard them if verification fails.
// The raw form is JSON text stored without its surrounding message string quotes.
func StreamText(ctx context.Context, codec, size int, id string, source io.Reader, raw bool, reserve func(int) error, emit func([]byte) error) (err error) {
	if size < 1 || size > MaxBytes || emit == nil {
		return fault.Errorf(diag.ContentInvalidStoredTextLengthOrPreviewLimit)
	}
	decoded, closeDecoded, err := openTextStream(codec, size, source, reserve, streamTextScratch)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeDecoded()) }()
	input := io.LimitReader(decoded, int64(size)+1)
	digest := sha256.New()
	buffer := make([]byte, 32<<10)
	var parser textStreamParser
	if raw {
		parser = &streamedRawJSON{}
	} else {
		parser = &streamedJSONString{segment: make([]byte, 0, 32<<10)}
	}
	total, emptyReads := 0, 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := input.Read(buffer)
		if n == 0 && readErr == nil {
			emptyReads++
			if emptyReads >= 100 {
				return io.ErrNoProgress
			}
		} else {
			emptyReads = 0
		}
		if n > 0 {
			total += n
			if total > size {
				return fault.Errorf(diag.ContentStoredPayloadLengthExceeded)
			}
			if _, err := digest.Write(buffer[:n]); err != nil {
				return err
			}
			err = parser.write(buffer[:n], emit)
			if err != nil {
				return err
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if total != size || hex.EncodeToString(digest.Sum(nil)) != id {
		return fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
	}
	if err := parser.finish(emit); err != nil {
		return err
	}
	return ctx.Err()
}

// Leave room in the 32 KiB decoding buffers for two framing quotes.
// A full segment keeps enough lookahead for an escaped surrogate pair.
const stringSegmentBytes = (32 << 10) - 2

type streamedJSONString struct {
	segment       []byte
	decoder       blockText
	started, done bool
}

func (p *streamedJSONString) write(body []byte, emit func([]byte) error) error {
	for len(body) > 0 {
		if !p.started || p.done {
			value := body[0]
			body = body[1:]
			if jsonSpace(value) {
				continue
			}
			if p.done {
				return fault.Errorf(diag.ContentInvalidStoredTextSuffix)
			}
			if value != '"' {
				return fault.Errorf(diag.ContentStoredTextMustBeAJSONString)
			}
			p.started = true
			continue
		}

		take := min(len(body), stringSegmentBytes-len(p.segment))
		quote := bytes.IndexByte(body[:take], '"')
		if quote >= 0 {
			take = quote + 1
		}
		p.segment = append(p.segment, body[:take]...)
		body = body[take:]
		if quote >= 0 {
			// The backslashes can begin in the preceding source read.
			end := len(p.segment) - 1
			start := end
			for start > 0 && p.segment[start-1] == '\\' {
				start--
			}
			if (end-start)%2 == 0 {
				p.segment = p.segment[:end]
				p.done = true
				continue
			}
		}
		if len(p.segment) == stringSegmentBytes {
			end := JSONStringChunkEnd(p.segment, stringSegmentBytes-12)
			if err := p.flushPrefix(end, emit); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *streamedJSONString) finish(emit func([]byte) error) error {
	if !p.done {
		return fault.Errorf(diag.ContentIncompleteStoredText)
	}
	if len(p.segment) == 0 {
		return nil
	}
	return p.flushPrefix(len(p.segment), emit)
}

func (p *streamedJSONString) flushPrefix(count int, emit func([]byte) error) error {
	value, err := p.decoder.decode(p.segment[:count], true)
	if err != nil {
		return fault.Errorf(diag.ContentInvalidStoredTextPrefix)
	}
	if err := emit(value); err != nil {
		return err
	}
	p.segment = append(p.segment[:0], p.segment[count:]...)
	return nil
}
