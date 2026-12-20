// Purpose: Return rejected native candidates as paired tool results without performing side effects.
// Pattern: Native tool dialogue recovery.
// Usage: The decision loop records non-execution before a bounded new decision on the user's request.
// Related: internal/agent/run/codemode.go, internal/agent/run/journal.go, internal/agent/context/conversation.go.
package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *execution) rejectInvalidCall(ctx context.Context, reply modelapi.Response, problem error) error {
	call := reply.Calls[0]
	detail := fmt.Sprintf("%s: %v", call.Name, problem)
	if err := s.returnToolFeedback(ctx, reply, detail, problem); err != nil {
		return err
	}
	signature := callSignature(call.Name, call.Arguments, []byte(problem.Error()))
	if s.repeated(signature) >= repeatLimit {
		return faults.New(diagcatalog.FailedPrecondition, diagcatalog.RunRepeatedInvalidCall, s.runner.Redact(detail))
	}
	return s.emit(runrecord.Event{Kind: "retry", Text: diagcatalog.Text(diagcatalog.RunRetryInvalidToolCall)})
}

func (s *execution) returnToolFeedback(ctx context.Context, reply modelapi.Response, detail string, problem error) error {
	calls := append([]toolapi.Call(nil), reply.Calls...)
	if len(calls) == 0 || len(calls) > toolapi.MaxCalls {
		return faults.Errorf(diagcatalog.RunInvalidNativeCallCount)
	}
	for i, call := range calls {
		calls[i] = s.identifyCall(call)
		if err := call.Check(); err != nil {
			return err
		}
	}
	assistant := modelapi.Message{Role: "assistant", Content: reply.Text, Reasoning: reply.Reasoning, ReasoningState: reply.ReasoningState, Calls: calls, PreserveObservations: true}
	records := make([]runrecord.Entry, 0, 2*len(calls)+2)
	records = append(records, runrecord.Entry{Message: &assistant})
	events := make([]runrecord.Event, len(calls))
	receipts := make([]runrecord.EventReference, len(calls))
	for i, call := range calls {
		feedback := detail
		kind := "tool_skipped"
		var field, expected, actual string
		var issues []toolapi.ArgumentIssue
		var truncated bool
		// Report one rejected decision and pair every unexecuted call with its reason.
		if problem != nil && i == 0 {
			kind = "tool_failed"
			s.result.HadToolFailure = true
			feedback = problem.Error()
			var invalid *toolapi.ArgumentError
			if errors.As(problem, &invalid) {
				if len(invalid.Issues) == 1 {
					issue := invalid.Issues[0]
					field, expected, actual = issue.Field, issue.Expected, issue.Actual
				} else {
					truncated = invalid.Truncated
					issues = make([]toolapi.ArgumentIssue, 0, len(invalid.Issues))
					for _, issue := range invalid.Issues {
						issue.Field = s.runner.Redact(issue.Field)
						issue.Expected = s.runner.Redact(issue.Expected)
						issue.Actual = s.runner.Redact(issue.Actual)
						issues = append(issues, issue)
					}
				}
			}
		}
		feedback = s.runner.Redact(feedback)
		visible := feedback
		if len(issues) > 0 {
			feedback = diagcatalog.Text(diagcatalog.ToolCorrectArguments)
		}
		body, err := json.Marshal(struct {
			CallID    string                  `json:"call_id"`
			Tool      string                  `json:"tool"`
			Field     string                  `json:"field,omitempty"`
			Expected  string                  `json:"expected,omitempty"`
			Actual    string                  `json:"actual,omitempty"`
			Issues    []toolapi.ArgumentIssue `json:"issues,omitempty"`
			Truncated bool                    `json:"truncated,omitempty"`
			Feedback  string                  `json:"feedback"`
			Executed  bool                    `json:"executed"`
		}{CallID: call.ID, Tool: call.Name, Field: s.runner.Redact(field), Expected: s.runner.Redact(expected), Actual: s.runner.Redact(actual), Issues: issues, Truncated: truncated, Feedback: feedback})
		if err != nil {
			return err
		}
		message := modelapi.Message{Role: "tool", Content: string(body), ToolCallID: call.ID, ToolName: call.Name}
		events[i] = runrecord.Event{Kind: kind, Text: "Not executed: " + visible, CallID: call.ID, Call: &calls[i], Output: body}
		if kind == "tool_failed" {
			events[i].ErrorCode = diagcatalog.InvalidArgument
		}
		records = append(records, runrecord.Entry{Message: &message}, runrecord.Entry{Event: &events[i], Receipt: &receipts[i]})
	}
	s.checkpoint.Observation = s.runner.Redact(detail)
	checkpoint, err := s.checkpointEvent()
	if err != nil {
		return err
	}
	records = append(records, runrecord.Entry{Event: &checkpoint})
	if err := s.saveEntries(ctx, records); err != nil {
		return err
	}
	for i, event := range events {
		if receipts[i].Sequence > 0 {
			event.Reference = &receipts[i]
		}
		if err := s.emit(event); err != nil {
			return err
		}
	}
	return nil
}
