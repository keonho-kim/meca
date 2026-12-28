// Purpose: Reduce automatic observations after an undefined script return.
// Pattern: Late model projection over bounded, committed results with History references.
// Usage: finishCode calls this before flushing the fallback. Scripts never see summaries.
// Related: internal/agent/run/code_fallback.go, internal/tools/rtk/pipe.go.
package run

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

// Keep automatic previews within the same aggregate budget as the unfiltered fallback.
// Decide after the script finishes, when explicit values and superseded reads are known.
func (c *codeExecution) previewFallback(ctx context.Context, redact func(string) string, success bool) error {
	f := &c.fallback
	recoverable := success && len(c.sources) == c.calls && len(f.pending) == c.calls
	// Each automatic observation already carries its own saved_output.
	// An unsaved lookup (such as History) needs the reference inline instead.
	for i := range f.pending {
		recoverable = recoverable && f.pending[i].Saved != ""
	}
	if recoverable {
		for _, src := range c.verbatim {
			src.ref = ""
		}
	}
	retire := false
	f.held = 0
	for i := range f.pending {
		o := &f.pending[i]
		if success {
			original := len(o.Value)
			if o.Saved != "" {
				o.Value = mcpPreview(o.Value)
			}
			if selected := c.verbatim.project(ctx, o.Value, redact); selected != nil {
				o.Value = selected
				if o.sequence > 0 {
					o.Ref = tool.HistoryRef(o.sequence)
				}
			}
			retire = retire || len(o.Value) < original
		}
		if o.Saved != "" && len(o.Value) > inlineOutputBytes {
			if err := o.preview(inlineOutputBytes / 8); err != nil {
				return err
			}
		}
		f.held += cap(o.Value)
	}
	if !retire {
		return nil
	}
	complete := c.verbatim.complete()
	small := f.held <= tool.InlineEvidenceBytes
	for i := range f.pending {
		o := &f.pending[i]
		if !complete || o.sequence == 0 {
			o.Ref = ""
		}
		small = small && o.Ref != ""
	}
	if recoverable && !f.Truncated && !small {
		c.paged = true
	}
	return nil
}

// Servers may provide identical JSON as both structured data and plain
// text. Compare the bytes without converting numbers or changing keys.
func mcpPreview(raw json.RawMessage) json.RawMessage {
	if !bytes.Contains(raw, []byte(`"structuredContent"`)) {
		return raw
	}
	var reply struct {
		Status string                    `json:"status"`
		Value  map[string]jsontext.Value `json:"value"`
	}
	if jsonv2.Unmarshal(raw, &reply) != nil || reply.Status != "ok" || string(reply.Value["isError"]) == "true" || string(reply.Value["truncated"]) == "true" {
		return raw
	}
	var content [1]struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	structured := reply.Value["structuredContent"]
	if len(structured) == 0 || jsonv2.Unmarshal(reply.Value["content"], &content, jsonv2.RejectUnknownMembers(true)) != nil ||
		content[0].Type != "text" || content[0].Text != string(structured) {
		return raw
	}
	delete(reply.Value, "content")
	short, err := json.Marshal(codemode.OK(reply.Value))
	if err != nil || len(short) >= len(raw) {
		return raw
	}
	return short
}
