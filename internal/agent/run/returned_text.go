// Purpose: Show compact views of unchanged tool data in the next model request.
// Pattern: Replace verified JSON spans only, preserving derived values and siblings.
// Usage: Automatic results, explicit returns, console and History share this path.
// Related: internal/agent/run/original_values.go, internal/tools/rtk/columns.go.
package run

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/tools/rtk"
)

func (sources originals) project(ctx context.Context, body []byte, redact func(string) string) []byte {
	if len(sources) == 0 || len(body) < rtk.MinBytes || ctx.Err() != nil {
		return nil
	}
	lease := processmemory.NewPayloadLease()
	defer lease.Close()
	if lease.Resize(len(body)*8) != nil {
		return nil
	}
	return sources.projectJSON(ctx, body, redact, true)
}

func (sources originals) projectJSON(ctx context.Context, body []byte, redact func(string) string, encoded bool) []byte {
	var out []byte
	pos := 0
	ok := visitValues(body, func(start, end int, key fingerprint, data []byte) {
		if start < pos {
			return
		}
		src := sources[key]
		var short []byte
		if src != nil {
			short = src.replace(ctx, key.array, data, redact)
		} else if !key.array && encoded && len(data) > 0 {
			// Only open one complete JSON string, never arbitrary embedded fragments.
			if first := jsontext.Value(data).Kind(); (first == '{' || first == '[') && json.Valid(data) {
				if inner := sources.projectJSON(ctx, data, redact, false); inner != nil {
					short, _ = jsontext.AppendQuote(nil, inner)
				}
			}
		}
		if len(short) > 0 && len(short) < end-start {
			out = append(out, body[pos:start]...)
			out = append(out, short...)
			pos = end
		}
	})
	if !ok || pos == 0 {
		return nil
	}
	return append(out, body[pos:]...)
}

// A nil preview is untried. Cache a miss as an empty slice for the rest of
// this script, including when both its return and console carry the data.
func (src *original) replace(ctx context.Context, array bool, data []byte, redact func(string) string) []byte {
	if src.preview != nil {
		return src.preview
	}
	src.preview = []byte{}
	var v rtk.View
	if array {
		v = rtk.Rows(ctx, data, src.ref)
	} else {
		v = rtk.Text(ctx, string(data), src.ref)
	}
	view := v.Body
	if len(data) > inlineOutputBytes && (len(view) == 0 || len(view) > inlineOutputBytes) {
		v.Truncated = true
		view, _ = json.Marshal(struct {
			Preview   string `json:"preview"`
			Truncated bool   `json:"truncated"`
			Saved     string `json:"saved_output,omitempty"`
		}{resultPreview(data), true, src.ref})
	}
	if len(view) == 0 || len(view) >= len(data)*3/4 {
		return nil
	}
	// A filtered or factored string can introduce a credential not present
	// verbatim in the input. Reject that view instead of changing exact data.
	if safe, err := redaction.RedactJSON(view, redact); err == nil && bytes.Equal(safe, view) {
		src.preview = view
		src.lossless = !v.Truncated
	}
	return src.preview
}
