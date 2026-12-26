// Purpose: Compare serialized model traffic without retaining request bodies.
// Pattern: Opt-in execution-local fingerprints, independent of provider caching.
// Usage: HTTP adapters compare final bytes. Agents correlate logged metrics with usage.
// Related: internal/provider/httpclient/generation.go, internal/agent/run/run.go.
package model

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"io"
	"sync"

	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

type traceKey struct{}
type wireTrace struct {
	mu       sync.Mutex
	index    int
	prefix   int
	previous int
	blocks   []uint64
	messages [][32]byte
}

func TraceRequests(ctx context.Context) context.Context {
	if !diagnostics.Enabled(ctx, diag.RuntimePhase) {
		return ctx
	}
	return context.WithValue(ctx, traceKey{}, new(wireTrace))
}

// Log only the verified lower bound at block granularity. No digest is logged.
func ObserveWire(ctx context.Context, request Request, body io.Reader, size int) {
	t, _ := ctx.Value(traceKey{}).(*wireTrace)
	if t == nil || len(request.Tools) == 0 || body == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var buf [1024]byte
	prefix, offset, i := 0, 0, 0
	for {
		n, err := io.ReadFull(body, buf[:])
		if n > 0 {
			h := sha256.Sum256(buf[:n])
			k := binary.BigEndian.Uint64(h[:8])
			if i < len(t.blocks) && t.blocks[i] == k && prefix == offset {
				prefix += n
			}
			if i < len(t.blocks) {
				t.blocks[i] = k
			} else {
				t.blocks = append(t.blocks, k)
			}
			i++
			offset += n
		}
		if err != nil {
			break
		}
	}
	t.blocks = t.blocks[:i]
	previousMessages := len(t.messages)
	changed, kind := -1, "envelope"
	for i, m := range request.Messages {
		h := sha256.New()

		calls, state := m.NativeFingerprint()
		h.Write(calls[:])
		h.Write(state[:])
		for _, img := range m.Images {
			io.WriteString(h, img.Digest)
		}
		for _, field := range []string{m.Role, m.Content, m.ToolName, m.ToolCallID, m.Reasoning, m.ProviderID, m.ModelID} {
			var length [8]byte
			binary.BigEndian.PutUint64(length[:], uint64(len(field)))
			h.Write(length[:])
			for len(field) > 0 {
				n := copy(buf[:], field)
				h.Write(buf[:n])
				field = field[n:]
			}
		}
		var fp [32]byte
		h.Sum(fp[:0])
		if changed < 0 && (i >= len(t.messages) || fp != t.messages[i]) {
			changed, kind = i, m.Role
			if m.TransientObservation {
				kind = "observation"
			} else if len(m.Calls) > 0 {
				kind = "tool_call"
			} else if len(m.Images) > 0 {
				kind = "image"
			}
		}
		if i < len(t.messages) {
			t.messages[i] = fp
		} else {
			t.messages = append(t.messages, fp)
		}
	}
	if changed < 0 && len(t.messages) > len(request.Messages) {
		changed, kind = len(request.Messages), "removed"
	}
	t.messages = t.messages[:len(request.Messages)]
	t.index++
	diagnostics.Log(ctx, diag.RuntimePhase, "phase", "wire_prefix", "wire_index", t.index,
		"bytes", size, "previous_bytes", t.previous, "prefix_bytes", prefix, "suffix_bytes_upper", size-prefix,
		"previous_messages", previousMessages, "changed_message", changed, "operation", kind)
	t.previous, t.prefix = size, prefix
}

func ObserveCache(ctx context.Context, u *TokenUsage) {
	t, _ := ctx.Value(traceKey{}).(*wireTrace)
	if t == nil || u == nil || u.Breakdown.MeasuredInput == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.previous > 0 {
		estimate := int64(float64(u.Input) * float64(t.prefix) / float64(t.previous))
		diagnostics.Log(ctx, diag.RuntimePhase, "phase", "cache_comparison", "wire_index", t.index,
			"prefix_token_estimate", estimate, "cache_read", u.CacheRead, "cache_write", u.CacheWrite,
			"input_tokens", u.Input, "output_tokens", u.Output)
	}
}
