// Purpose: Reuse owned text and image groups before provider conversion without copying large keys.
// Pattern: Execution-owned immutable encoding cache with content fingerprints.
// Usage: The scoped HTTP generator calls Encoder.Messages before tokenization and Encode.
// Related: internal/provider/protocol/encoded_history.go, internal/provider/protocol/cloud_sources.go, internal/provider/httpclient/request.go.
package protocol

import (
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
	keys        []sourceIdentity
	from, count int
	images      []bool
	roles       []string
}

type wireIdentity struct {
	role, content, thinking, reasoning, reasoningContent, toolID, toolName string
	raw                                                                    [32]byte
}

// Messages returns immutable prepared DTOs for this encoder's next serial
// request. Consume them with Encode or TokenizerBody before changing originals;
// native arguments and continuation bytes remain owned by the current caller.
func (e *Encoder) Messages(kind connection.ProviderKind, model string, source []modelapi.Message) ([]Message, error) {
	return e.prepareMessages(kind, model, source, Controls{}, false)
}

// RequestMessages invalidates old wire bytes before reusing a cached call/result pair.
func (e *Encoder) RequestMessages(kind connection.ProviderKind, request modelapi.Request, controls Controls) ([]Message, error) {
	return e.prepareMessages(kind, request.ModelID, request.Messages, controls, kind != connection.VLLM)
}

func (e *Encoder) prepareMessages(kind connection.ProviderKind, model string, source []modelapi.Message, controls Controls, pack bool) ([]Message, error) {
	if kind == connection.Claude || kind == connection.Gemini {
		return e.cloudMessages(kind, model, source)
	}
	if e == nil {
		return Messages(kind, source)
	}
	if e.kind != kind || e.model != model || e.functionTools != controls.FunctionTools {
		e.Clear()
	}
	e.kind, e.model, e.functionTools = kind, model, controls.FunctionTools
	if !cacheSized(source) {
		e.clearHistory()
		return Messages(kind, source)
	}
	// Carry verified JSON fragments, not one full provider DTO per cached
	// message. vLLM still needs the individual records for its tokenizer.
	previous := e.groups
	reused, offset, entries := 0, 0, 0
	for reused < len(previous) && offset < len(source) {
		end := groupEnd(source, offset)
		g := previous[reused]
		if g.from != entries || g.count == 0 || entries+g.count > len(e.history) || e.history[entries].source.group != g || !stableGroup(source[offset:end]) || !g.matches(source[offset:end]) {
			break
		}
		offset = end
		entries += g.count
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
			prefix.hasImages = prefix.hasImages || entry.source.group.images[entry.source.ordinal]
		}
		out = append(out, prefix)
	} else {
		for j := range entries {
			entry := &e.history[j]
			pos := entry.source
			out = append(out, Message{Role: pos.group.roles[pos.ordinal], Content: "", encoded: entry.json, source: pos, sourceBytes: 512 + len(entry.json), hasImages: pos.group.images[pos.ordinal]})
		}
	}
	shift := entries - expand
	cacheable := true
	for i := offset; i < len(source); {
		end := groupEnd(source, i)
		cacheable = cacheable && stableGroup(source[i:end])
		converted, err := Messages(kind, source[i:end])
		if err != nil {
			e.Clear()
			return nil, err
		}
		if !cacheable {
			for j := range converted {
				converted[j].transient = true
			}
			out = append(out, converted...)
			i = end
			continue
		}
		keys := make([]sourceIdentity, end-i)
		for at := i; at < end; at++ {
			keys[at-i] = identifySource(source[at])
		}
		group := &sourceGroup{keys: keys, from: len(out) + shift, count: len(converted), images: make([]bool, len(converted)), roles: make([]string, len(converted))}
		for j, message := range converted {
			key := sourcePosition{group: group, ordinal: j}
			message.source = key
			group.images[j] = message.HasImages()
			group.roles[j] = message.Role
			out = append(out, message)
		}
		e.groups = append(e.groups, group)
		i = end
	}
	if len(previous) > len(e.groups) {
		clear(previous[len(e.groups):])
	}
	return out, nil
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

func (g *sourceGroup) matches(source []modelapi.Message) bool {
	return sameSource(g.keys, source)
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
	calls, state := m.NativeFingerprint()
	key := sourceIdentity{role: m.Role, content: m.Content, reasoning: m.Reasoning, toolID: m.ToolCallID, toolName: m.ToolName, incomplete: m.Incomplete, calls: calls, state: state}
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
