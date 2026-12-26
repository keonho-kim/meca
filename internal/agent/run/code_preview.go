// Purpose: Reduce only automatic command observations after an undefined script return.
// Pattern: Late model projection over bounded, committed results with History references.
// Usage: finishCode calls this before flushing the fallback. Scripts never see summaries.
// Related: internal/agent/run/code_fallback.go, internal/tools/rtk/pipe.go.
package run

import (
	"context"
	"encoding/json"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	"github.com/keonho-kim/meca/internal/tools/rtk"
)

func (f *codeFallback) previewCommands(ctx context.Context, redact func(string) string) {
	for i := range f.pending {
		o := &f.pending[i]
		if !o.shellPreview || len(o.Value) < rtk.MinBytes {
			continue
		}
		o.Value = commandPreview(ctx, o.Value, redact)
	}
}

func commandPreview(ctx context.Context, raw json.RawMessage, redact func(string) string) json.RawMessage {
	lease := processmemory.NewPayloadLease()
	defer lease.Close()
	if lease.Resize(len(raw)*6) != nil {
		return raw
	}
	var result struct {
		Value struct{ ID, Stdout, Stderr string }
	}
	if json.Unmarshal(raw, &result) != nil || result.Value.Stderr != "" {
		return raw
	}
	summary := rtk.Preview(ctx, result.Value.Stdout)
	if summary == "" {
		return raw
	}
	// Use the same preview marker as other bounded observations. No shortened
	// string is presented as stdout, and saved_output still restores the original.
	preview, err := json.Marshal(codemode.OK(struct {
		ID        string `json:"id"`
		ExitCode  int    `json:"exitCode"`
		Preview   string `json:"preview"`
		Truncated bool   `json:"truncated"`
	}{result.Value.ID, 0, redact(summary), true}))
	if err != nil || len(preview) >= len(raw) {
		return raw
	}
	return preview
}
