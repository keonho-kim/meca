// Purpose: Render oversized masked JSON as bounded text without exposing JSON fragments.
// Pattern: Streaming projection of validated string segments and structural separators.
// Usage: A history page keeps only its own byte range. A top-level content string replaces metadata.
// Related: internal/storage/content/stream_projection.go, internal/storage/sqlite/tool_history.go.
package content

import (
	"context"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"io"
	"strings"
)

// TextWindow discards earlier metadata if the document has a primary text body.
type TextWindow interface {
	io.Writer
	ResetText()
}

type evidenceText struct {
	out                               TextWindow
	depth                             int
	key, primary, selected, continued bool
}

func (e *evidenceText) structure(b []byte) error {
	if e.selected {
		return nil
	}
	for _, v := range b {
		switch v {
		case '{', '[':
			e.depth++
			e.key = v == '{' && e.depth == 1
			e.primary = false
		case '}', ']':
			e.depth--
			e.key = false
		case ',':
			e.key = e.depth == 1
			e.primary = false
		default:
			if v != ':' && !jsonSpace(v) {
				e.primary = false
			}
		}
	}
	if len(b) == 0 {
		return nil
	}
	_, err := io.WriteString(e.out, separators.Replace(string(b)))
	return err
}

var separators = strings.NewReplacer("{", "", "}", "", "[", "", "]", "", ",", "\n", ":", ": ")

func (e *evidenceText) scalar(text string, final bool) error {
	if e.selected && !e.primary {
		return nil
	}
	if e.key {
		e.primary = final && !e.continued && text == "content"
		e.key = !final
	} else if e.primary && !e.selected {
		e.out.ResetText()
		e.selected = true
	}
	e.continued = !final
	_, err := io.WriteString(e.out, text)
	if e.selected && final {
		e.primary = false
	}
	return err
}

// StreamEvidence reads a verified original once and never retains a whole JSON scalar.
func StreamEvidence(ctx context.Context, out TextWindow, pump func(context.Context, func([]byte) error) error, mask func() func(string, bool) string) error {
	return streamJSONProjection(ctx, out, pump, mask, false, &evidenceText{out: out})
}

// StreamVerifiedEvidence is only for original readers that validate syntax,
// length and digest as part of the same traversal. All output is provisional.
func StreamVerifiedEvidence(ctx context.Context, out TextWindow, pump func(context.Context, func([]byte) error) error, mask func() func(string, bool) string) error {
	if mask == nil {
		return fault.Errorf(diag.DetailMaskFactoryRequired)
	}
	stream := jsonOriginalStream{ctx: ctx, output: out, newMask: mask, evidence: &evidenceText{out: out}}
	return pump(ctx, stream.write)
}
