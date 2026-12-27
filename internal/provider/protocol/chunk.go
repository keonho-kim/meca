// Purpose: Translate individual provider chunks and their completion and usage state.
// Pattern: Stateful stream decoder.
// Usage: Created per model response by the provider stream reader.
// Related: internal/provider/protocol/stream.go, internal/provider/protocol/native/frame.go, internal/agent/model/model.go, internal/provider/connection/connection.go.

package protocol

import (
	"cmp"
	"errors"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	modelconn "github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/protocol/chat"
	"github.com/keonho-kim/meca/internal/provider/protocol/claude"
	"github.com/keonho-kim/meca/internal/provider/protocol/gemini"
	"github.com/keonho-kim/meca/internal/provider/protocol/native"
	"github.com/keonho-kim/meca/internal/provider/protocol/ollama"
	"github.com/keonho-kim/meca/internal/provider/protocol/responses"
)

type streamState struct {
	headerCost               *float64
	chatInput, chatOutput    *int64
	chatCache, chatReasoning *int64
	chatCost                 *float64
	router                   chat.ReasoningState
	native.State
	responses  responses.Decoder
	provider   modelconn.ProviderKind
	chatFinish string
	claude     claude.Decoder
	gemini     gemini.Decoder
}

func (state *streamState) consume(content []byte, single bool, emit func(modelapi.Event) error) error {
	if state.provider == modelconn.Claude {
		return state.claude.Consume(content, single, &state.State, emit)
	}
	if state.provider == modelconn.Gemini {
		return state.gemini.Consume(content, single, &state.State, emit)
	}
	if modelconn.UsesResponses(state.provider) {
		state.responses.Retain = state.provider == modelconn.OpenAI
		return state.responses.Consume(content, single, &state.State, emit)
	}
	isOllama := state.provider == modelconn.Ollama
	var frame native.Frame
	var err error
	if isOllama {
		frame, err = ollama.Decode(content)
	} else {
		frame, err = chat.Decode(content, single)
	}
	input, output := frame.Input, frame.Output
	if input != nil && (*input < 0 || *input > modelapi.MaxCallTokens) || output != nil && (*output < 0 || *output > modelapi.MaxCallTokens) {
		return faults.Errorf(diagcatalog.ProtocolInvalidProviderTokenUsage)
	}
	// Some chat servers send prompt counts once and completion counts
	// or cost in subsequent frames. Merge only within this response.
	if !isOllama && (input != nil || output != nil || frame.Cost != nil) {
		if input != nil {
			state.chatInput = input
			state.chatCache = frame.CacheRead
		}
		if output != nil {
			state.chatOutput = output
			state.chatReasoning = frame.ReasoningTokens
		}
		if frame.Cost != nil {
			state.chatCost = frame.Cost
		}
		input, output = state.chatInput, state.chatOutput
		frame.CacheRead, frame.Cost = state.chatCache, state.chatCost
	}
	var observed *modelapi.TokenUsage
	if input != nil && output != nil {
		state.Usage = &modelapi.TokenUsage{Input: *input, Output: *output}
		if frame.CacheRead != nil {
			state.Usage.CacheRead = *frame.CacheRead
			state.Usage.Breakdown.MeasuredInput = state.Usage.Input
		}
		if state.chatReasoning != nil {
			state.Usage.Breakdown.Reasoning = *state.chatReasoning
			state.Usage.Breakdown.MeasuredOutput = *output
		}
		if state.provider == modelconn.OpenRouter || state.provider == modelconn.LiteLLM {
			state.Usage.Cost = frame.Cost
			if state.Usage.Cost == nil {
				state.Usage.Cost = state.headerCost
			}
		}
		if err := state.Usage.Check(); err != nil {
			return err
		}
		observed = state.Usage
		state.Completion.DecodeDuration = frame.DecodeDuration
	}
	if err != nil {
		return state.EmitFailedUsage(err, emit)
	}
	state.Received = true
	message := frame.Message
	if frame.Done != nil {
		state.Finished = *frame.Done
	}
	if frame.Reason != nil {
		reason := *frame.Reason
		if !isOllama && reason != "" {
			state.chatFinish = reason
		}
		if reasonErr := sanitizeReason(reason); reasonErr != nil {
			state.Failure = reasonErr
		}
	}

	// Compatible endpoints use different aliases, sometimes in the same frame.
	reason := cmp.Or(message.Thinking, message.ReasoningContent, message.Reasoning)
	opaqueProgress := false
	if state.provider == modelconn.OpenRouter {
		previous := state.router.Progress()
		text, err := state.router.Add(message.ReasoningDetails, !single)
		if err != nil {
			return err
		}
		if text != "" || reason == "" {
			reason = text
		}
		opaqueProgress = state.router.Progress() != previous
	}
	if observed == nil && (message.Content != "" || reason != "") {
		state.Usage = nil
	}
	beforeCalls := state.Calls.Bytes()
	if len(message.Calls) > 0 && string(message.Calls) != "null" && string(message.Calls) != "[]" {
		if err := state.Calls.Add(message.Calls, isOllama, single); err != nil {
			return err
		}
	}
	progress := state.Calls.Bytes() > beforeCalls || opaqueProgress
	if message.Content != "" || reason != "" || observed != nil || progress {
		return emit(modelapi.Event{DecodeDuration: frame.DecodeDuration, Progress: progress, ToolBytes: max(0, state.Calls.Bytes()-beforeCalls), Delta: message.Content, Thinking: reason, Streaming: state.Streaming, Usage: observed})
	}
	return nil
}

func (state *streamState) complete(emit func(modelapi.Event) error) error {
	if state.Failure != nil {
		return state.EmitFailedUsage(state.Failure, emit)
	}
	// Chat Completions may report final usage after finish_reason and then
	// close cleanly. Keep reading until the SSE terminator or EOF.
	finished := state.Finished || state.chatFinish == "stop" || state.chatFinish == "tool_calls"
	if !finished || !state.Received {
		return state.interrupted(faults.Transient(faults.Errorf(diagcatalog.ProtocolModelStreamEndedBeforeCompletion)), emit)
	}
	calls, err := state.Calls.Complete()
	if err != nil {
		return state.EmitFailedUsage(err, emit)
	}
	if state.chatFinish == "tool_calls" && len(calls) == 0 {
		err := &modelapi.ToolCallError{Detail: diagcatalog.Text(diagcatalog.ProtocolToolFinishWithoutCalls)}
		return state.EmitFailedUsage(err, emit)
	}
	continuation := state.Continuation
	if state.router.HasData() {
		continuation, err = state.router.Continuation()
		if err != nil {
			return err
		}
	}
	event := state.Completion
	event.Done, event.Streaming, event.Usage = true, state.Streaming, state.Usage
	event.Calls, event.ReasoningState = calls, continuation
	return emit(event)
}

func (state *streamState) interrupted(cause error, emit func(modelapi.Event) error) error {
	if modelconn.UsesResponses(state.provider) {
		if err := state.responses.EmitPartial(state.Streaming, emit); err != nil {
			return errors.Join(cause, err)
		}
	}
	return cause
}
