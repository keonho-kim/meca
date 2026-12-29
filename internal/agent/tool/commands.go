// Purpose: Expose owned command lifecycle, completion facts and management guidance to the runtime.
// Pattern: Consumer-owned resource lifecycle contract.
// Usage: The runtime binds commands to one request and commits completed observations serially.
// Related: internal/tools/local/commands.go, internal/agent/run/commands.go.
package tool

import (
	"context"
	"io"
)

type observationKey struct{}

// WithObservationWake lets an instruction release command observers without cancelling jobs.
func WithObservationWake(ctx context.Context, ready <-chan struct{}) context.Context {
	return context.WithValue(ctx, observationKey{}, ready)
}

func ObservationWake(ctx context.Context) <-chan struct{} {
	ready, _ := ctx.Value(observationKey{}).(<-chan struct{})
	return ready
}

// CommandManagementHint guides subsequent native calls for an existing running command.
var CommandManagementHint = "Use " + NativeCall("wait_command", "id") + " for finite work, " +
	NativeAction("cancel_command").Verb + " for temporary work, " +
	NativeAction("keep_command").Verb + " only on request. Recover IDs with " +
	NativeCall("list_command_runs", "") + ". Do not restart."

// CommandActive includes a queued command that has not acquired its mutation targets.
func CommandActive(status string) bool {
	return status == "running" || status == "waiting" || status == "finalizing"
}

func (r *CommandRun) ExecutionKey() string {
	if r.ExecutionID != "" {
		return r.ExecutionID
	}
	return r.CallID
}

type CommandRun struct {
	Service          bool   `json:"service,omitempty"`
	Kept             bool   `json:"kept,omitempty"`
	ExecutionID      string `json:"-"`
	BatchID          string `json:"-"`
	CallID           string "json:\"-\""
	ID               string "json:\"command_id\""
	Command          string "json:\"command\""
	Status           string "json:\"status\""
	ExitCode         *int   "json:\"exit_code,omitempty\""
	ElapsedMillis    int64  "json:\"elapsed_millis\""
	LastOutputMillis *int64 "json:\"last_output_millis\""
}

type CommandCompletion struct {
	ParentExecutionID                         string
	ID, CallID, ExecutionID, BatchID, Command string
	Result                                    Result
}

type CommandExecutor interface {
	BeginCommands(context.Context)
	StopCommands()
	HasCommands() bool
	// Subscribe before collecting. A single signal may cover several completions.
	CommandUpdates() <-chan struct{}
	CommandActivity() []CommandRun
	CollectCommands() ([]CommandCompletion, error)
	CommandCapture(context.Context, string, io.Writer) error
	AcknowledgeCommand(string) error
}
