// Purpose: Reuse owned text and image groups before provider conversion without copying large keys.
// Pattern: Execution-owned immutable encoding cache with content fingerprints.
// Usage: The scoped HTTP generator calls Encoder.Messages before tokenization and Encode.
// Related: internal/provider/protocol/encoded_history.go, internal/provider/protocol/cloud_sources.go, internal/provider/httpclient/request.go.
package protocol

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"hash"
	"slices"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type sourceIdentity struct {
	role, content, reasoning, toolID, toolName string
	incomplete                                 bool
	calls, state                               [32]byte
	images                                     [32]byte
}

// A wire entry needs a position inside the verified source group, not a
// second fingerprint of the entire model message.
type sourcePosition struct {
	group   *sourceGroup
	ordinal int
}

type sourceGroup struct {
	keys    []sourceIdentity
	outputs []sourceOutput
	from    int
}

type sourceOutput struct {
	role      string
	hasImages bool
}

func (g *sourceGroup) end() int { return g.from + len(g.outputs) }

type wireIdentity struct {
	role, content, thinking, reasoning, reasoningContent, toolID, toolName string
	raw                                                                    [32]byte
}

// Messages returns immutable prepared DTOs for this encoder's next serial
// request. Consume them with Encode or TokenizerBody before changing originals;
// native arguments and continuation bytes remain owned by the current caller.
func (e *Encoder) Messages(ctx context.Context, kind connection.ProviderKind, model string, source []modelapi.Message) ([]Message, error) {
	return e.prepareMessages(ctx, kind, model, source, Controls{}, false)
}

// RequestMessages invalidates old wire bytes before reusing a cached call/result pair.
func (e *Encoder) RequestMessages(ctx context.Context, kind connection.ProviderKind, request modelapi.Request, controls Controls) ([]Message, error) {
	return e.prepareMessages(ctx, kind, request.ModelID, request.Messages, controls, true)
}

func (e *Encoder) prepareMessages(ctx context.Context, kind connection.ProviderKind, model string, source []modelapi.Message, controls Controls, pack bool) ([]Message, error) {
	if kind == connection.Claude || kind == connection.Gemini {
		return e.cloudMessages(ctx, kind, model, source)
	}
	if e == nil {
		return Messages(ctx, kind, source)
	}
	if e.kind != kind || e.model != model || e.functionTools != controls.FunctionTools {
		e.Clear()
	}
	e.kind, e.model, e.functionTools = kind, model, controls.FunctionTools
	if !cacheSized(source) {
		e.clearHistory()
		return Messages(ctx, kind, source)
	}
	// The tokenizer and generation requests can both replay a packed prefix.
	previous := e.groups
	reused, offset, entries := 0, 0, 0
	for reused < len(previous) && offset < len(source) {
		end := groupEnd(source, offset)
		g := previous[reused]
		if g.from != entries || len(g.outputs) == 0 || g.end() > len(e.history) || e.history[entries].source.group != g {
			break
		}
		if !stableGroup(source[offset:end]) || !sameSource(g.keys, source[offset:end]) {
			break
		}
		offset = end
		entries = g.end()
		reused++
	}
	e.groups = previous[:reused]
	expand := entries
	if pack && entries > 0 {
		expand = 1
	}
	out := make([]Message, 0, expand+len(source)-offset)
	if pack && entries > 0 {
		prefix := Message{source: e.history[0].source, prefix: make([][]byte, entries)}
		for j := range entries {
			entry := &e.history[j]
			prefix.prefix[j] = entry.json
			prefix.hasImages = prefix.hasImages || entry.source.group.outputs[entry.source.ordinal].hasImages
		}
		out = append(out, prefix)
	} else {
		out = e.appendEncoded(out, 0, entries)
	}
	shift := entries - expand
	cacheable := true
	for i := offset; i < len(source); {
		end := groupEnd(source, i)
		cacheable = cacheable && stableGroup(source[i:end])
		start := len(out)
		// An edited receipt invalidates the remote prefix but independent later
		// groups can still reuse their exact local encoding. Never reuse across
		// changed positions, a transient observation or a partial native group.
		if at := len(e.groups); cacheable && at < len(previous) {
			g := previous[at]
			if g.from == start+shift && g.end() <= len(e.history) && len(g.outputs) > 0 &&
				e.history[g.from].source.group == g && sameSource(g.keys, source[i:end]) {
				out = e.appendEncoded(out, g.from, g.end())
				e.groups = append(e.groups, g)
				i = end
				continue
			}
		}
		var err error
		out, err = appendMessages(ctx, out, kind, source[i:end])
		if err != nil {
			e.Clear()
			return nil, err
		}
		converted := out[start:]
		if !cacheable {
			for j := range converted {
				converted[j].transient = true
			}
			i = end
			continue
		}
		keys := make([]sourceIdentity, end-i)
		for at := i; at < end; at++ {
			keys[at-i] = identifySource(source[at])
		}
		group := &sourceGroup{keys: keys, from: start + shift, outputs: make([]sourceOutput, len(converted))}
		for j := range converted {
			message := &converted[j]
			message.source = sourcePosition{group: group, ordinal: j}
			group.outputs[j] = sourceOutput{role: message.Role, hasImages: message.HasImages()}
		}
		e.groups = append(e.groups, group)
		i = end
	}
	if len(previous) > len(e.groups) {
		clear(previous[len(e.groups):])
	}
	return out, nil
}

func (e *Encoder) appendEncoded(out []Message, from, end int) []Message {
	for i := from; i < end; i++ {
		entry := &e.history[i]
		pos := entry.source
		output := pos.group.outputs[pos.ordinal]
		out = append(out, Message{Role: output.role, Content: "", encoded: entry.json, source: pos, sourceBytes: 512 + len(entry.json), hasImages: output.hasImages})
	}
	return out
}

func groupEnd(source []modelapi.Message, i int) int {
	end := i + 1
	if source[i].Role == "tool" {
		for end < len(source) && source[end].Role == "tool" {
			end++
		}
	}
	return end
}

func stableGroup(messages []modelapi.Message) bool {
	return !slices.ContainsFunc(messages, func(m modelapi.Message) bool { return m.TransientObservation })
}

func cacheSized(source []modelapi.Message) bool {
	size := 0
	for _, m := range source {
		size += 512 + len(m.Content) + len(m.Reasoning) + len(m.ReasoningState)
		for _, image := range m.Images {
			size += len(image.Data)*4/3 + 1024
		}
		for _, call := range m.Calls {
			size += len(call.Arguments) + len(call.Name) + len(call.ID)
		}
		if size >= cacheThreshold {
			return true
		}
	}
	return false
}

func sameSource(keys []sourceIdentity, source []modelapi.Message) bool {
	if len(keys) != len(source) {
		return false
	}
	for i, m := range source {
		if identifySource(m) != keys[i] {
			return false
		}
	}
	return true
}

func identifySource(m modelapi.Message) sourceIdentity {
	key := sourceIdentity{role: m.Role, content: m.Content, reasoning: m.Reasoning, toolID: m.ToolCallID, toolName: m.ToolName, incomplete: m.Incomplete}
	if len(m.Calls) > 0 || len(m.ReasoningState) > 0 {
		key.calls, key.state = m.NativeFingerprint()
	}
	if len(m.Images) > 0 {
		h := sha256.New()
		for _, image := range m.Images {
			fingerprintPart(h, []byte(image.Digest))
			fingerprintPart(h, []byte(image.Path))
			fingerprintPart(h, []byte(image.MIME))
			fingerprintPart(h, []byte(image.Format))
			var dimensions [32]byte
			binary.LittleEndian.PutUint64(dimensions[:8], uint64(image.Width))
			binary.LittleEndian.PutUint64(dimensions[8:16], uint64(image.Height))
			binary.LittleEndian.PutUint64(dimensions[16:24], uint64(len(image.Data)))
			if image.Representative {
				dimensions[24] = 1
			}
			fingerprintPart(h, dimensions[:])
		}
		copy(key.images[:], h.Sum(nil))
	}
	return key
}

func identifyWire(m Message) wireIdentity {
	content, _ := m.Content.(string)
	key := wireIdentity{role: m.Role, content: content, thinking: m.Thinking, reasoning: m.Reasoning, reasoningContent: m.ReasoningContent, toolID: m.ToolCallID, toolName: m.ToolName}
	if len(m.Calls) > 0 || len(m.ReasoningDetails) > 0 || len(m.continuation) > 0 {
		h := sha256.New()
		fingerprintPart(h, m.Calls)
		fingerprintPart(h, m.continuation)
		for _, raw := range m.ReasoningDetails {
			fingerprintPart(h, raw)
		}
		copy(key.raw[:], h.Sum(nil))
	}
	if len(m.nativeCalls) > 0 {
		h := sha256.New()
		fingerprintPart(h, key.raw[:])
		for _, call := range m.nativeCalls {
			fingerprintPart(h, []byte(call.ID))
			fingerprintPart(h, []byte(call.Name))
			fingerprintPart(h, call.Arguments)
		}
		copy(key.raw[:], h.Sum(nil))
	}
	return key
}

func fingerprintPart(h hash.Hash, raw []byte) {
	var size [8]byte
	binary.LittleEndian.PutUint64(size[:], uint64(len(raw)))
	h.Write(size[:])
	h.Write(raw)
}
