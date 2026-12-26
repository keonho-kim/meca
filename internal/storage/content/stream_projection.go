// Purpose: Project streamed text or JSON through a caller-supplied mask with bounded scalar scratch.
// Pattern: Bounded streaming wire projection.
// Usage: API and terminal original readers supply verified source streams and their credential mask.
// Related: internal/storage/content/block_encode.go, internal/serverapi/detail/cache.go, internal/tui/session/original_document.go.
package content

import (
	"context"
	"io"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func StreamMasked(ctx context.Context, out io.Writer, jsonValue bool, pump func(context.Context, func([]byte) error) error, newMask func() func(string, bool) string) error {
	if !jsonValue {
		if newMask == nil {
			return fault.Errorf(diag.DetailMaskFactoryRequired)
		}
		mask := newMask()
		if err := pump(ctx, func(body []byte) error { _, err := io.WriteString(out, mask(string(body), false)); return err }); err != nil {
			return err
		}
		_, err := io.WriteString(out, mask("", true))
		return err
	}
	return streamJSONProjection(ctx, out, pump, newMask, false, nil)
}

// StreamJSONText decodes a root JSON string while preserving other JSON value types and number notation.
func StreamJSONText(ctx context.Context, out io.Writer, pump func(context.Context, func([]byte) error) error, newMask func() func(string, bool) string) error {
	return streamJSONProjection(ctx, out, pump, newMask, true, nil)
}

func streamJSONProjection(ctx context.Context, out io.Writer, pump func(context.Context, func([]byte) error) error, newMask func() func(string, bool) string, unquote bool, evidence *evidenceText) error {
	if newMask == nil {
		return fault.Errorf(diag.DetailMaskFactoryRequired)
	}
	stream := jsonOriginalStream{ctx: ctx, output: out, newMask: newMask, unquote: unquote, evidence: evidence}
	var syntax rawJSONSyntax
	if err := pump(ctx, func(body []byte) error {
		if !syntax.write(body) {
			return fault.Errorf(diag.RedactionInvalidCompleteUTFJSON)
		}
		return stream.write(body)
	}); err != nil {
		return err
	}
	if stream.quoted || len(stream.pending) != 0 || !syntax.complete() {
		return fault.Errorf(diag.RedactionInvalidCompleteUTFJSON)
	}
	return nil
}

type jsonOriginalStream struct {
	ctx             context.Context
	output          io.Writer
	newMask         func() func(string, bool) string
	quotedText      QuotedText
	decoder         blockText
	quoted, escaped bool
	pending         []byte
	mask            func(string, bool) string
	root            byte
	unquote         bool
	evidence        *evidenceText
}

func (s *jsonOriginalStream) write(body []byte) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	for len(body) > 0 {
		if !s.quoted {
			at := 0
			for at < len(body) && body[at] != '"' {
				if s.root == 0 && !jsonSpace(body[at]) {
					s.root = body[at]
				}
				at++
			}
			if s.evidence != nil {
				if err := s.evidence.structure(body[:at]); err != nil {
					return err
				}
			} else if _, err := s.output.Write(body[:at]); err != nil {
				return err
			}
			body = body[at:]
			if len(body) == 0 {
				return nil
			}
			if s.root == 0 {
				s.root = '"'
			}
			if s.evidence == nil && (!s.unquote || s.root != '"') {
				if err := s.literal("\""); err != nil {
					return err
				}
			}
			s.quoted = true
			s.mask = s.newMask()
			body = body[1:]
			continue
		}
		value := body[0]
		body = body[1:]
		if value == '"' && !s.escaped {
			if err := s.flush(true); err != nil {
				return err
			}
			if s.evidence == nil && (!s.unquote || s.root != '"') {
				if err := s.literal("\""); err != nil {
					return err
				}
			}
			s.quoted = false
			continue
		}
		s.pending = append(s.pending, value)
		if s.escaped {
			s.escaped = false
		} else {
			s.escaped = value == '\\'
		}
		if len(s.pending) > 8<<10+16 {
			if err := s.flush(false); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *jsonOriginalStream) flush(final bool) error {
	end := len(s.pending)
	if !final {
		end = JSONStringChunkEnd(s.pending, 8<<10)
	}
	text, err := s.decoder.decode(s.pending[:end], true)
	if err != nil {
		return err
	}
	masked := s.mask(string(text), final)
	if s.evidence != nil {
		if err := s.evidence.scalar(masked, final); err != nil {
			return err
		}
	} else if s.unquote && s.root == '"' {
		if _, err := io.WriteString(s.output, masked); err != nil {
			return err
		}
	} else {
		if err := s.quotedText.WritePart(s.output, masked); err != nil {
			return err
		}
	}
	s.pending = append(s.pending[:0], s.pending[end:]...)
	return nil
}

func (s *jsonOriginalStream) literal(text string) error {
	_, err := io.WriteString(s.output, text)
	return err
}
