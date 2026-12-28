// Purpose: Reuse validated native source groups without repeatedly parsing unchanged tool argument objects.
// Pattern: Execution-owned immutable DTO snapshots under half the shared encoding budget.
// Usage: Encoder.Messages checks source fingerprints; native wire fragments use the remaining budget.
// Related: internal/provider/protocol/cloud_history.go, internal/provider/protocol/source_history.go.
package protocol

import (
	"context"
	"slices"

	"github.com/keonho-kim/meca/internal/provider/protocol/native"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

// A separate nonzero-size identity never pins a source group or argument buffer
// through a wire cache entry. Returned prepared DTOs are immutable, like other Encoder.Messages values.
type cloudSourceID byte

type cloudSourceGroup struct {
	keys     []sourceIdentity
	messages []Message
	bytes    int
}

func (e *Encoder) cloudMessages(ctx context.Context, kind connection.ProviderKind, model string, source []modelapi.Message) ([]Message, error) {
	if e == nil {
		return Messages(ctx, kind, source)
	}
	if e.kind != kind || e.model != model {
		e.Clear()
	}
	e.kind, e.model = kind, model
	if !cacheSized(source) {
		e.cloudGroups, e.cloudSourceBytes = nil, 0
		e.cloud, e.cloudInitial, e.cloudRetained = nil, "", 0
		return Messages(ctx, kind, source)
	}
	previous := e.cloudGroups
	e.cloudGroups, e.cloudSourceBytes = e.cloudGroups[:0], 0
	out := make([]Message, 0, len(source))
	cacheable := true
	for index, groupIndex := 0, 0; index < len(source); groupIndex++ {
		end := groupEnd(source, index)
		cacheable = cacheable && stableGroup(source[index:end])
		start := len(out)
		var group *cloudSourceGroup
		if cacheable && groupIndex < len(previous) && sameSource(previous[groupIndex].keys, source[index:end]) {
			group = previous[groupIndex]
			out = append(out, group.messages...)
			// Only tool results can span multiple source messages in a group.
			if current := &source[index]; current.Role == "assistant" {
				out[start].nativeCalls = current.Calls
				if !current.Incomplete {
					out[start].continuation = current.ReasoningState
				}
			}
		} else {
			var err error
			out, err = appendMessages(ctx, out, kind, source[index:end])
			if err != nil {
				e.Clear()
				return nil, err
			}
		}
		converted := out[start:]
		if !cacheable {
			for i := range converted {
				converted[i].transient = true
			}
			index = end
			continue
		}
		weight := 0
		if group == nil {
			weight = cloudGroupBytes(source[index:end], converted)
		} else {
			weight = group.bytes
		}
		if groupIndex == len(e.cloudGroups) && e.cloudSourceBytes+weight <= min(e.limit()/2, e.limit()-e.tools.bytes) {
			if group == nil {
				for at := range converted {
					converted[at].cloudSource = new(cloudSourceID)
				}
				group = &cloudSourceGroup{keys: make([]sourceIdentity, end-index), messages: snapshotCloudMessages(converted), bytes: weight}
				for at := index; at < end; at++ {
					group.keys[at-index] = identifySource(source[at])
				}
			}
			e.cloudGroups = append(e.cloudGroups, group)
			e.cloudSourceBytes += group.bytes
		}
		index = end
	}
	if len(previous) > len(e.cloudGroups) {
		clear(previous[len(e.cloudGroups):])
	}
	if len(e.cloudGroups) == 0 {
		e.cloudGroups = nil
	} else if cap(e.cloudGroups) > max(16, 2*len(e.cloudGroups)) {
		e.cloudGroups = append([]*cloudSourceGroup(nil), e.cloudGroups...)
	}
	for len(e.cloud) > 0 && e.cloudRetained > e.limit()-e.cloudSourceBytes-e.tools.bytes {
		last := len(e.cloud) - 1
		e.cloudRetained -= e.cloud[last].retainedBytes()
		e.cloud[last] = cloudEntry{}
		e.cloud = e.cloud[:last]
	}
	e.shrinkCloud()
	return out, nil
}

func snapshotCloudMessages(source []Message) []Message {
	out := slices.Clone(source)
	for index := range out {
		message := &out[index]
		// Source fingerprints prove validation; the current caller rebinds these
		// immutable originals. Never retain a second argument/continuation body.
		message.Calls, message.continuation, message.nativeCalls = nil, nil, nil
		if parts, ok := message.Content.([]native.ContentPart); ok {
			owned := slices.Clone(parts)
			for at := range owned {
				if owned[at].ImageURL != nil {
					value := *owned[at].ImageURL
					owned[at].ImageURL = &value
				}
			}
			message.Content = owned
		}
	}
	return out
}

func cloudGroupBytes(source []modelapi.Message, messages []Message) int {
	weight := 1024 + 512*(len(source)+len(messages))
	for _, message := range source {
		weight += len(message.Role) + len(message.Content) + len(message.Reasoning) + len(message.ToolCallID) + len(message.ToolName)
	}
	for _, message := range messages {
		if parts, ok := message.Content.([]native.ContentPart); ok {
			for _, part := range parts {
				if part.ImageURL != nil {
					weight += len(part.ImageURL.URL)
				}
			}
		}
	}
	return weight
}
