// Purpose: Shorten verified tool text in complete stdout arguments for model context.
// Pattern: Span-based projection preserving original stream ordering and diagnostics.
// Usage: finishCode calls this on the masked console after the journal envelope is encoded.
// Related: internal/agent/run/returned_text.go, internal/tools/codemode/console.go.
package run

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (sources originals) projectConsole(ctx context.Context, raw []byte, parts []codemode.StdoutSegment, redact func(string) string) []byte {
	if len(parts) == 0 || len(sources) == 0 || ctx.Err() != nil {
		return nil
	}
	lease := processmemory.NewPayloadLease()
	defer lease.Close()
	if lease.Resize(len(raw)*5) != nil {
		return nil
	}
	var log struct {
		Stdout    string `json:"stdout,omitempty"`
		Stderr    string `json:"stderr,omitempty"`
		Truncated bool   `json:"truncated,omitempty"`
	}
	if json.Unmarshal(raw, &log) != nil {
		return nil
	}
	var out []byte
	pos := 0
	for _, part := range parts {
		if part.Start < pos || part.End > len(log.Stdout) || part.Start >= part.End {
			return nil
		}
		arg := []byte(log.Stdout[part.Start:part.End])
		var preview []byte
		if src := sources[fingerprint{hash: sha256.Sum256(arg)}]; src != nil {
			preview = src.replace(ctx, false, arg, redact)
		} else if json.Valid(arg) {
			preview = sources.project(ctx, arg, redact)
		}
		if len(preview) == 0 {
			continue
		}
		out = append(out, log.Stdout[pos:part.Start]...)
		out = append(out, preview...)
		pos = part.End
	}
	if pos == 0 {
		return nil
	}
	log.Stdout = redact(string(append(out, log.Stdout[pos:]...)))
	short, err := json.Marshal(log)
	if err != nil || len(short) >= len(raw) {
		return nil
	}
	return short
}
