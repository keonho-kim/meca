// Purpose: Collect bounded fallback results and references when a script omits a return.
// Pattern: Request-owned projection on the serial execution loop.
// Usage: acceptCodeResult collects successful outputs; finishCode includes them for undefined returns and model input.
// Related: internal/agent/run/code_result.go, internal/tools/codemode/contract.go.
package run

import (
	"encoding/json"
	"slices"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/tools/codemode"
)

type codeFallback struct {
	pending   []codeObservation
	held      int
	Outputs   []json.RawMessage `json:"outputs"`
	Truncated bool              `json:"truncated,omitempty"`
	bytes     int
}

// Keep small observations until the script chooses its own return. A large
// committed result needs only the preview already available at this boundary.
func (f *codeFallback) collect(output codeObservation) error {
	// Compare the masked result and the actual selection before truncation.
	// A later mutation clears readPath so a new version can never be hidden.
	if output.readPath != "" && output.Saved != "" {
		for i := len(f.pending) - 1; i >= 0; i-- {
			last := &f.pending[i]
			if last.readPath != output.readPath {
				continue
			}
			if last.readKey == output.readKey && last.Saved != "" {
				last.Saved, last.sequence = output.Saved, output.sequence
				return nil
			}
			break
		}
	}
	if output.Saved != "" && len(output.Value) > inlineOutputBytes && f.held+cap(output.Value) > codemode.MaxFallbackBytes {
		if err := output.preview(inlineOutputBytes / 8); err != nil {
			return err
		}
	}
	// Keep metadata mutable until all effects have settled. Overflow can
	// evict bytes but must not freeze a read before a later write supersedes it.
	if f.held+cap(output.Value) > codemode.MaxFallbackBytes {
		if output.Saved != "" {
			if f.held+32 > codemode.MaxFallbackBytes {
				f.Truncated = true
				return nil
			}
			output.Value = json.RawMessage(`{"truncated":true}`)
		} else {
			remaining := codemode.MaxFallbackBytes - f.held
			if remaining < 128 {
				f.Truncated = true
				return nil
			}
			end := jsonStringPrefix(output.Value, remaining-64)
			output.Value, _ = json.Marshal(struct {
				Excerpt   string `json:"excerpt"`
				Truncated bool   `json:"truncated"`
			}{string(output.Value[:end]), true})
			f.Truncated = true
		}
	}
	f.held += cap(output.Value)
	f.pending = append(f.pending, output)
	return nil
}

func (o *codeObservation) preview(edge int) error {
	value, err := json.Marshal(struct {
		Preview   string `json:"preview"`
		Truncated bool   `json:"truncated"`
	}{codemode.PreviewEdges(o.Value, o.Value, edge), true})
	if err == nil && len(value) < len(o.Value) {
		o.Value = value
		o.Ref = ""
	}
	return err
}

// A preview of the outer JSON would lose small observations in the middle.
// Keep those intact and divide the remaining preview space among larger
// recoverable responses. Sort pointers so delivery order stays unchanged.
func (f *codeFallback) previewBatch() error {
	if len(f.pending) < 2 || f.held <= inlineOutputBytes {
		return nil
	}
	total, saved := 0, 0
	for _, o := range f.pending {
		total += len(o.Value) + len(o.Saved) + len(o.Tool) + len(o.Action)
		if o.Saved != "" {
			saved++
		}
	}
	if total <= inlineOutputBytes || saved == 0 {
		return nil
	}
	remaining := inlineOutputBytes / 4 // Two edges, as in resultPreview.
	items := make([]*codeObservation, 0, saved)
	for i := range f.pending {
		o := &f.pending[i]
		if o.Saved == "" {
			remaining -= len(o.Value)
		} else {
			items = append(items, o)
		}
	}
	slices.SortFunc(items, func(a, b *codeObservation) int { return len(a.Value) - len(b.Value) })
	for i, o := range items {
		share := remaining / (len(items) - i)
		if len(o.Value) > share {
			// Allow for JSON string escaping when embedding both edges.
			if err := o.preview(share / 4); err != nil {
				return err
			}
		}
		remaining -= len(o.Value)
	}
	return nil
}

func (f *codeFallback) flush() error {
	for _, o := range f.pending {
		if o.Ref != "" {
			o.Saved = ""
		}
		if f.bytes+3 >= codemode.MaxFallbackBytes {
			f.Truncated = true
			break
		}
		if err := f.retain(o); err != nil {
			return err
		}
	}
	f.pending = nil
	f.held = 0
	return nil
}

func (f *codeFallback) retain(output codeObservation) error {
	remaining := codemode.MaxFallbackBytes - 2 - f.bytes // Array brackets.
	if len(f.Outputs) > 0 {
		remaining-- // Separator before the next output.
	}
	if remaining <= 0 {
		f.Truncated = true
		return nil
	}
	original := output.Value
	output.Value = nil
	// Small, ordinary outputs fit as-is. Encode once, including metadata.
	if len(original) <= remaining/6 {
		output.Value = original
		body, err := json.Marshal(output)
		if err != nil {
			return err
		}
		if len(body) <= remaining {
			f.append(body)
			return nil
		}
		output.Value = nil
	}
	metadata, err := json.Marshal(output)
	if err != nil {
		return err
	}
	valueBudget := remaining - len(metadata) + len("null")
	if compactJSONFits(original, valueBudget) {
		output.Value = original
	} else {
		f.Truncated = true
		const emptyExcerpt = `{"excerpt":"","truncated":true}`
		end := jsonStringPrefix(original, valueBudget-len(emptyExcerpt))
		if end <= 0 {
			return nil
		}
		output.Value, err = json.Marshal(struct {
			Excerpt   string `json:"excerpt"`
			Truncated bool   `json:"truncated"`
		}{string(original[:end]), true})
		if err != nil {
			return err
		}
	}
	body, err := json.Marshal(output)
	if err != nil {
		return err
	}
	f.append(body)
	return nil
}

func (f *codeFallback) append(body json.RawMessage) {
	if len(f.Outputs) > 0 {
		f.bytes++
	}
	f.bytes += len(body)
	f.Outputs = append(f.Outputs, body)
}

// Inputs are validated and redacted before admission. Count encoding/json's
// compact, HTML-escaped form before allocating a potentially oversized result.
func compactJSONFits(body []byte, budget int) bool {
	inString, escaped := false, false
	for i := 0; i < len(body); i++ {
		c := body[i]
		if !inString && (c == ' ' || c == '\n' || c == '\r' || c == '\t') {
			continue
		}
		size := 1
		if c == '<' || c == '>' || c == '&' {
			size = 6
		} else if c == 0xe2 && i+2 < len(body) && body[i+1] == 0x80 && (body[i+2] == 0xa8 || body[i+2] == 0xa9) {
			size = 6 // U+2028 and U+2029 become Unicode escapes.
			i += 2
		}
		budget -= size
		if budget < 0 {
			return false
		}
		if escaped {
			escaped = false
		} else if c == '\\' && inString {
			escaped = true
		} else if c == '"' {
			inString = !inString
		}
	}
	return budget >= 0
}

// Count actual JSON string escapes and stop only at a complete UTF-8 character.
// Quotes around the excerpt are already included in its empty JSON envelope.
func jsonStringPrefix(body []byte, budget int) int {
	end := 0
	for end < len(body) {
		r, width := utf8.DecodeRune(body[end:])
		encoded := width
		switch r {
		case '"', '\\', '\b', '\f', '\n', '\r', '\t':
			encoded = 2
		case '<', '>', '&', '\u2028', '\u2029':
			encoded = 6
		default:
			if r < 0x20 {
				encoded = 6
			}
		}
		if encoded > budget {
			break
		}
		budget -= encoded
		end += width
	}
	return end
}

// An earlier read of the file just replaced is stale. Keep its recovery
// reference and all unrelated observations, including subsequent reads.
func (f *codeFallback) supersede(path string) {
	if path == "" {
		return
	}
	for i := range f.pending {
		o := &f.pending[i]
		if o.readPath == path {
			f.held -= cap(o.Value)
			o.Value = json.RawMessage(`{"superseded":true}`)
			f.held += cap(o.Value)
			o.readPath = ""
		}
	}
}
