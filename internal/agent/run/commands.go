// Purpose: Preserve asynchronous command completions and resolve outstanding commands before reporting.
// Pattern: Serial resource observation boundary.
// Usage: The decision loop collects results; request shutdown cancels and joins owned commands.
// Related: internal/agent/tool/commands.go, internal/agent/run/run.go.
package run

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (s *execution) collectCommands(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	commands, ok := s.runner.Tools.(toolapi.CommandExecutor)
	if !ok {
		return false, nil
	}
	completed, err := commands.CollectCommands()
	if err != nil {
		return false, errors.Join(errRuntimeRecord, err)
	}
	var terminal error
	for _, finished := range completed {
		failure, err := s.commitCommand(ctx, commands, finished)
		if err != nil {
			return false, err
		}
		if failure != nil {
			terminal = errors.Join(terminal, errRuntimeRecord, failure)
		}
	}
	return len(completed) > 0, terminal
}

// The staged original is owned by this completion only, including failures.
func (s *execution) commitCommand(ctx context.Context, commands toolapi.CommandExecutor, finished toolapi.CommandCompletion) (captureFailure, errorDuringCommit error) {
	result := finished.Result
	var capture runrecord.Event
	if !commandOutputUnavailable(result) {
		err := s.captureCommand(ctx, commands, finished.ID, &capture)
		if capture.PreparedCapture != nil {
			defer capture.PreparedCapture.Close()
		}
		if err != nil {
			result, err = s.failedCommandCapture(result, finished.ID, err)
			if err != nil {
				return nil, errors.Join(errRuntimeRecord, err)
			}
		}
	}
	status := "tool_succeeded"
	if result.Failed {
		status = "tool_failed"
	}
	if interrupted(nil, result) {
		status = "tool_interrupted"
	}
	arguments, err := json.Marshal(struct {
		Command string `json:"command"`
	}{Command: finished.Command})
	if err != nil {
		return nil, errors.Join(errRuntimeRecord, err)
	}
	call := toolapi.Call{ID: finished.CallID, ExecutionID: finished.ExecutionID, ParentExecutionID: finished.ParentExecutionID, BatchID: finished.BatchID, Name: "execute_command", Arguments: arguments}
	op := toolapi.Operation{RunID: s.checkpoint.ID, CallID: finished.CallID, Name: "execute_command", Command: finished.Command, Started: result.Started, Status: status, Process: result.Process, Failure: result.Failure, Result: result.Summary, Revision: s.checkpoint.ChangeRevision}
	s.checkpoint.Work.Observe(op)
	s.checkpoint.Observation = result.Summary
	s.result.HadToolFailure = s.result.HadToolFailure || status == "tool_failed"
	event := runrecord.Event{Kind: "command_finished", CallID: call.ID, Call: &call, Operation: &op, Output: result.Content, Capture: capture.Capture, PreparedCapture: capture.PreparedCapture, Text: result.Summary}
	checkpoint, err := s.checkpointEvent()
	if err != nil {
		return nil, err
	}
	events := []runrecord.Event{event, checkpoint}
	visible, err := codemode.ModelOutput(call.Name, result.Content)
	if err != nil {
		return nil, errors.Join(errRuntimeRecord, err)
	}
	message := modelapi.Message{Role: "system", Content: string(visible), ToolCallID: call.ID, ToolName: call.Name}
	if err := s.save(ctx, message, events...); err != nil {
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if s.commandPreviewFrom == 0 && s.context.messages[len(s.context.messages)-1].ResultSequence > 0 {
		s.commandPreviewFrom = len(s.context.messages)
	}
	if err := commands.AcknowledgeCommand(finished.ID); err != nil {
		return nil, errors.Join(errRuntimeRecord, err)
	}
	s.commandRevision++
	event.Reference = events[0].Reference
	event.Capture, event.PreparedCapture = nil, nil
	if err := s.emit(event); err != nil && !errors.Is(err, context.Canceled) && ctx.Err() == nil {
		return nil, err
	}
	if commandOutputUnavailable(result) {
		return result.Failure, nil
	}
	return nil, nil
}

func commandOutputUnavailable(result toolapi.Result) bool {
	return result.Failure != nil && diag.Semantic(result.Failure.Code) == diag.PersistenceFailed
}

// Never infer a process lifetime from its command line or elapsed time.
// A plain final reply is not an instruction to wait or to leave a process alive.
// commandStatus is a live snapshot. Service ownership and archival belong to
// the runtime. Only commands the agent can still settle need a decision.
func (s *execution) commandStatus() string {
	commands, ok := s.runner.Tools.(toolapi.CommandExecutor)
	if !ok || !commands.HasCommands() {
		return ""
	}
	ids, _ := unsettledCommands(commands.CommandActivity())
	if ids == "" {
		return ""
	}
	if s.commandReview != "" {
		return diag.Text(diag.CommandReview, ids, toolapi.CommandManagementHint)
	}
	return "Outstanding commands: " + ids + ". Settle by ID before answering."
}

func unsettledCommands(runs []toolapi.CommandRun) (string, bool) {
	var ids strings.Builder
	services := false
	for _, cmd := range runs {
		if cmd.Status != "running" && cmd.Status != "waiting" {
			continue
		}
		if cmd.Service {
			services = true
			continue
		}
		if ids.Len() > 0 {
			ids.WriteString(", ")
		}
		ids.WriteString(cmd.ID)
		ids.WriteString(" (")
		ids.WriteString(cmd.Status)
		ids.WriteByte(')')
	}
	return ids.String(), services
}

func (s *execution) pendingCommands(ctx context.Context) (bool, error) {
	commands, ok := s.runner.Tools.(toolapi.CommandExecutor)
	if !ok || !commands.HasCommands() {
		return false, ctx.Err()
	}
	if changed, err := s.collectCommands(ctx); changed || err != nil {
		return changed, err
	}
	ids, services := unsettledCommands(commands.CommandActivity())
	if ids != "" {
		if ids == s.commandReview {
			return false, fault.New(diag.FailedPrecondition, diag.CommandUnresolved, ids)
		}
		s.commandReview = ids
		return true, nil
	}
	if services {
		return false, nil
	}
	// Only output archival or a just-completed command remains. Subscribe before
	// collecting so a completion cannot race the transition into the wait.
	updates := commands.CommandUpdates()
	for commands.HasCommands() {
		if changed, err := s.collectCommands(ctx); changed || err != nil {
			return changed, err
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-updates:
		}
	}
	return false, nil
}

func (s *execution) stopCommands(ctx context.Context) error {
	commands, ok := s.runner.Tools.(toolapi.CommandExecutor)
	if !ok {
		return nil
	}
	commands.StopCommands()
	flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	_, err := s.collectCommands(flush)
	return err
}
