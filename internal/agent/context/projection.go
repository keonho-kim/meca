// Purpose: Reuse sanitized immutable history while invalidating changed messages and native groups.
// Pattern: Request-scoped projection cache.
// Usage: One execution owns Projection; Build bypasses it without a redaction revision source.
// Related: internal/agent/context/request.go, internal/agent/context/conversation.go, internal/agent/run/context.go.
package context

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/redaction"
)

type projectedMessage struct {
	message             modelapi.Message
	paired, keep        bool
	bytes, visibleBytes int
	condensed           string
	repeatOf            int
	group               *readBatch
	retired, reason     string
}

// Messages and their call/state bytes are immutable after entering execution
// history. This cache retains references, not another copy of large bodies.
type Projection struct {
	sources           []modelapi.Message
	headers           []modelapi.Message
	journal           bool
	valid             int
	entries           []projectedMessage
	skills            []guideSnapshot
	version           int
	model             string
	system            instructionSnapshot
	memory            summarySnapshot
	work              workSnapshot
	cache             cacheObservation
	workThrough       int
	updates           []workStep
	updateBytes       int
	archived, omitted int
	UnchangedMessages int
	catalog           summarySnapshot
}

// Reclaim returns exclusively borrowed request headers after the provider
// has finished. Drop every body and backing reference before reusing storage.
// This buffer belongs to one execution and goes away on a journal reset.
func (p *Projection) Reclaim(messages []modelapi.Message) {
	if p.journal && len(messages) > 0 {
		clear(messages[:cap(messages)])
		p.headers = messages[:0]
	}
}

// WorkBytes accounts for prior Team snapshots still contributing to a request.
func (p *Projection) WorkBytes() int { return p.updateBytes }

// ForgetMessage releases a retired tool page while keeping the unaffected prefix reusable.
func (p *Projection) ForgetMessage(index int) {
	if index < len(p.entries) {
		p.entries[index] = projectedMessage{}
		p.valid = min(p.valid, index)
	}
}

func (p *Projection) build(input Input) (modelapi.Request, error) {
	for range 2 {
		version := input.RedactionVersion()
		if p.version != version || p.model != input.Request.ModelID {
			*p = Projection{version: version, model: input.Request.ModelID}
		}
		request, err := p.buildOnce(input)
		if err != nil {
			*p = Projection{}
			return modelapi.Request{}, err
		}
		if input.RedactionVersion() == p.version {
			return request, nil
		}
		*p = Projection{}
	}
	return modelapi.Request{}, faults.Errorf(diagcatalog.ContextProtectedCredentialsChangedWhileAssemblingContextRebuild)
}

func (p *Projection) projectHistory(input Input) error {
	previous := p.entries
	common := 0
	switch {
	case input.journal:
		if p.journal && len(input.Messages) >= len(previous) {
			common = p.valid
		}
		p.sources = input.Messages
	default:
		// Independent callers may replace arbitrary headers, including in place.
		if p.journal {
			p.sources, p.valid = nil, 0
		}
		for common < min(p.valid, len(input.Messages)) && sameMessage(&p.sources[common], &input.Messages[common]) {
			common++
		}
		p.sources = slices.Replace(p.sources, common, len(p.sources), input.Messages[common:]...)
	}
	p.valid, p.journal = len(input.Messages), input.journal
	p.UnchangedMessages = max(0, common-p.omitted)
	from := pairingBoundary(input.Messages, common)
	archived := archiveBoundary(input.Messages)
	// Only the paired prefix is immutable. If history is truncated or
	// replaced, resurrect any script whose archive boundary disappeared.
	reset := archived < p.archived || from < p.archived
	if reset {
		common, from, p.archived, p.omitted = 0, 0, 0, 0
	}
	p.entries = slices.Grow(previous, max(0, len(input.Messages)-len(previous)))[:len(input.Messages)]
	remaining := 0
	for i := from; i < len(input.Messages); i++ {
		message := input.Messages[i]
		paired := false
		if remaining > 0 {
			paired = true
			remaining--
		} else if count := pairedGroup(input.Messages[i:]); count > 0 {
			paired = true
			remaining = count - 1
		}
		if i < common && previous[i].paired == paired && !(i+1 == common && paired && len(message.Calls) > 0) {
			continue
		}
		// A late or reclassified result can change its earlier assistant
		// call. Only positions before that whole group remain stable.
		if i < common {
			p.UnchangedMessages = min(p.UnchangedMessages, max(0, i-p.omitted))
		}
		projected, err := conversationMessage(message, paired)
		if err != nil {
			return err
		}
		// A shortened call cannot reuse a continuation bound to original arguments.
		if paired && len(message.Calls) == 1 && message.Calls[0].Name == "codemode" && input.Messages[i+1].CompactScript {
			projected.ReasoningState = nil
			projected.Reasoning = ""
			projected.Calls = slices.Clone(message.Calls)
			projected.Calls[0].Arguments = json.RawMessage(`{"code":"// Completed script omitted. See written_files in the result."}`)
		}
		projected.Images = slices.Clone(projected.Images)
		for i := range projected.Images {
			projected.Images[i].Path = input.Redact(projected.Images[i].Path)
		}
		projected.Content = input.Redact(projected.Content)
		if paired && message.Role == "tool" && message.ToolName == "codemode" && !message.TransientObservation && len(message.Images) == 0 && input.RepresentToolResult != nil {
			projected.Content = input.RepresentToolResult(projected.Content)
		}
		projected.Reasoning = input.Redact(projected.Reasoning)
		if err := redaction.CheckProtected(projected.ReasoningState, input.Redact); err != nil {
			return err
		}
		projected = projected.SealHistory()
		p.entries[i] = projectedMessage{message: projected, paired: paired, bytes: projected.ContextBytes()}
		if i >= archived && paired && message.ResultSequence > 0 && message.Evidence != nil {
			if message.Evidence.ReadKey != nil {
				p.linkRead(i, archived)
			}
			if p.entries[i].repeatOf == 0 {
				p.entries[i].group = readItems(&message, projected.Content)
			}
		}
	}
	if len(previous) > len(p.entries) {
		clear(previous[len(p.entries):])
	}
	if reset || archived != p.archived {
		p.archivePairs(archived)
		// A new task can change every earlier offset. Reposition volatile
		// updates and active guides against the new projection.
		p.ReleaseObservations()
		p.skills = nil
		p.UnchangedMessages = 0
	}
	return nil
}

func (p *Projection) appendHistory(input Input, messages []modelapi.Message) ([]modelapi.Message, int) {
	total := 0
	history := len(messages)
	consumed := p.selectReceipts(input, messages)
	var seen readGroup
	for i := range p.entries {
		entry := &p.entries[i]
		if entry.message.Role == "" {
			entry.visibleBytes = 0
			continue
		}
		m := entry.message
		entry.visibleBytes = entry.bytes
		if i >= p.archived && entry.condensed != "" {
			if entry.repeatOf != 0 {
				original := &p.entries[entry.repeatOf-1]
				// Consumed duplicates retain a direct recovery handle even
				// after the original is retired. Never expand them all on edit.
				if i < consumed || original.visibleBytes == original.bytes && original.message.Role == "tool" {
					m.Content = entry.condensed
				}
			} else if i < consumed {
				m.Content = entry.condensed
			}
			entry.visibleBytes += len(m.Content) - len(entry.message.Content)
		}
		if i >= p.archived {
			if m.Role == "user" || p.sources[i].Evidence != nil && len(p.sources[i].Evidence.Writes) > 0 {
				seen = nil
			}
			if entry.group != nil && entry.visibleBytes == entry.bytes {
				if seen == nil {
					seen = make(readGroup)
				}
				m.Content = seen.reuse(entry.group, p.sources[i].ResultSequence, m.Content, i < consumed)
				entry.visibleBytes += len(m.Content) - len(entry.message.Content)
			}
		}
		messages = append(messages, m)
		total += entry.visibleBytes
	}
	if !input.PreservePrefix || p.cache == cacheMiss || total >= input.capacity() {
		total -= p.retireEvidence(messages[history:], input.Redact)
	}
	return messages, total
}

func sameMessage(a, b *modelapi.Message) bool {
	if a.ResultSequence != b.ResultSequence || a.Evidence != b.Evidence || a.ID != b.ID || a.Role != b.Role ||
		a.ToolName != b.ToolName || a.ToolCallID != b.ToolCallID || a.ProviderID != b.ProviderID || a.ModelID != b.ModelID ||
		a.CompactScript != b.CompactScript || a.TransientObservation != b.TransientObservation ||
		a.Incomplete != b.Incomplete || a.PreserveObservations != b.PreserveObservations || a.AcknowledgesInput != b.AcknowledgesInput {
		return false
	}
	if a.Source != b.Source && (a.Source == nil || b.Source == nil || *a.Source != *b.Source) {
		return false
	}
	// Image snapshots are immutable. Compare identity and metadata without scanning pixel data.
	if !slices.EqualFunc(a.Images, b.Images, func(x, y media.Image) bool {
		return x.Path == y.Path && x.Digest == y.Digest && x.MIME == y.MIME && x.Format == y.Format &&
			x.Representative == y.Representative && x.Width == y.Width && x.Height == y.Height && len(x.Data) == len(y.Data)
	}) {
		return false
	}
	return a.Content == b.Content && a.Reasoning == b.Reasoning && bytes.Equal(a.ReasoningState, b.ReasoningState) &&
		slices.EqualFunc(a.Calls, b.Calls, func(x, y toolapi.Call) bool {
			return x.ID == y.ID && x.Name == y.Name && bytes.Equal(x.Arguments, y.Arguments)
		})
}
