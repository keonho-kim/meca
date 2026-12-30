// Purpose: Identify model inputs and wire values without retaining tool or image payloads.
// Pattern: Immutable source and protocol fingerprints.
// Usage: Both flat and grouped encoders compare identities before reusing bytes.
// Related: internal/provider/protocol/source_history.go, internal/provider/protocol/cloud_sources.go.
package protocol

import (
	"crypto/sha256"
	"encoding/binary"
	"hash"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
)

type sourceIdentity struct {
	role, content, reasoning, toolID, toolName string
	incomplete                                 bool
	calls, state                               [32]byte
	images                                     [32]byte
}

type wireIdentity struct {
	role, content, thinking, reasoning, reasoningContent, toolID, toolName string
	raw                                                                    [32]byte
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
		// Keep the interface escape local to native calls. Taking a slice
		// of key.raw here would heap-allocate every plain text identity.
		previous := key.raw
		fingerprintPart(h, previous[:])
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
