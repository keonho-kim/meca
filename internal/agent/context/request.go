// Purpose: Assemble each complete model request into one owned message array.
// Pattern: Context assembly with execution-owned projection and reuse.
// Usage: Runtime supplies retained history, instructions and the active request.
// Related: internal/agent/context/projection.go, internal/agent/context/instructions.go.
package context

import (
	"slices"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Input struct {
	journal                   bool
	ImageInput                bool
	PreservePrefix            bool
	Pricing                   modelapi.Pricing
	TeamUpdates               bool
	Request                   modelapi.Request
	System, Memory, Objective string
	Peer                      string
	ProjectRoot               string
	Observations              modelapi.WorkView
	CommandStatus             string
	ObservationContinuations  string
	Messages                  []modelapi.Message
	SkillCatalog              string
	SkillReads                []string
	Redact                    func(string) string
	MaxBytes, HistoryBytes    int
	Projection                *Projection
	RedactionVersion          func() int
	// RepresentToolResult is an optional measured transformation of model-only
	// result text. Projection invokes it after redaction and reuses adopted history.
	RepresentToolResult func(string) string
}

func (in Input) capacity() int {
	if in.HistoryBytes > 0 {
		return min(in.MaxBytes, in.HistoryBytes)
	}
	return in.MaxBytes
}

// ContainsRequest tests the precise user instruction, not a quoted copy in a
// tool result, summary or another agent's message.
func ContainsRequest(history []modelapi.Message, objective string) bool {
	if objective == "" {
		return true
	}
	for i := len(history) - 1; i >= 0; i-- {
		m := &history[i]
		if m.Role == "user" && m.Content == objective {
			return true
		}
	}
	return false
}

// BuildJournal borrows the execution's append-only journal. The owner must
// call ForgetMessage for an in-place replacement and reset the projection
// when loading a new journal. Other callers use Build with independent inputs.
func BuildJournal(input Input) (modelapi.Request, error) {
	input.journal = true
	return Build(input)
}

func Build(input Input) (modelapi.Request, error) {
	if input.Projection != nil && input.RedactionVersion != nil {
		return input.Projection.build(input)
	}
	var uncached Projection
	input.journal = true // No comparison is needed without a retained projection.
	input.RedactionVersion = func() int { return 0 }
	return uncached.build(input)
}

func (p *Projection) buildOnce(input Input) (modelapi.Request, error) {
	if err := p.projectHistory(input); err != nil {
		return modelapi.Request{}, err
	}
	size := 1 + len(input.Messages) - p.omitted + len(input.SkillReads)
	present := ContainsRequest(input.Messages, input.Objective)
	if !present {
		size++
	}
	if input.SkillCatalog != "" {
		size++
	}
	if input.Peer != "" {
		size++
	}
	if input.Memory != "" {
		size++
	}
	if input.Observations.Text != "" {
		size += len(p.updates) + 2
	}
	if input.CommandStatus != "" {
		size++
	}
	if input.ObservationContinuations != "" {
		size++
	}
	// Only headers explicitly returned by a completed send may be reused.
	// A retained request always keeps its original, independent slice.
	messages := slices.Grow(p.headers, size)
	p.headers = nil
	messages = append(messages, modelapi.Message{Role: "system", Content: p.instructions(input)})
	// Keep untrusted metadata outside system instructions and persistent history.
	if input.SkillCatalog != "" {
		if p.catalog.source != input.SkillCatalog {
			p.catalog = summarySnapshot{source: input.SkillCatalog, text: input.Redact(input.SkillCatalog)}
		}
		messages = append(messages, modelapi.Message{Role: "user", Content: p.catalog.text})
	} else {
		p.catalog = summarySnapshot{}
	}
	// Keep the shared system and tool prefix byte-identical between peers.
	// This private runtime fact is rebuilt even when history is compacted.
	if input.Peer != "" {
		messages = append(messages, modelapi.Message{Role: "user", Content: "Your name here is " + input.Redact(input.Peer) + "."})
	}
	if input.Memory != "" {
		messages = append(messages, modelapi.Message{Role: "user", Content: p.summary(input)})
	} else {
		p.memory = summarySnapshot{}
	}
	if !present && input.Memory != "" {
		messages = append(messages, modelapi.Message{Role: "user", Content: input.Redact(input.Objective)})
		present = true
	}
	prefix := len(messages)
	messages, bytes := p.appendHistory(input, messages)
	for _, message := range messages[:prefix] {
		bytes += message.ContextBytes()
	}
	if !input.ImageInput {
		for i := prefix; i < len(messages); i++ {
			if len(messages[i].Images) > 0 {
				bytes -= messages[i].ContextBytes()
				messages[i].Content += modelapi.ImageOmissionNotice
				messages[i].Images = nil
				bytes += messages[i].ContextBytes()
			}
		}
	}
	if !present {
		message := modelapi.Message{Role: "user", Content: input.Redact(input.Objective)}
		messages = append(messages, message)
		bytes += message.ContextBytes()
	}
	status := input.CommandStatus
	if status != "" {
		status = input.Redact(status)
	}
	available := input.capacity() - bytes - len(input.ObservationContinuations) - len(status)
	for _, text := range input.SkillReads {
		available -= len(text)
	}
	messages, workBytes := p.appendWork(input, messages, prefix, available)
	bytes += workBytes
	// Insert each guide at the decision that loaded it. Earlier turns and
	// their native pairs retain their original positions.
	messages, skillBytes := p.appendSkillReads(input, messages, prefix)
	bytes += skillBytes
	if status != "" {
		messages = append(messages, modelapi.Message{Role: "user", Content: status, TransientObservation: true})
		bytes += len(status)
	}
	if input.ObservationContinuations != "" {
		message := modelapi.Message{Role: "user", Content: input.ObservationContinuations}
		messages = append(messages, message)
		bytes += message.ContextBytes()
	}
	if bytes > input.MaxBytes && input.SkillCatalog != "" {
		bytes -= messages[1].ContextBytes()
		messages = slices.Delete(messages, 1, 2)
	}
	if bytes > input.MaxBytes {
		return modelapi.Request{}, &modelapi.ContextLimitError{Cause: faults.Errorf(diagcatalog.ContextFullConversationContextExceedsBytesNoMessages, input.MaxBytes)}
	}
	input.Request.Messages = messages
	return input.Request, nil
}
