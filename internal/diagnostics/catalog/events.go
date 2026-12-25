// Purpose: Own the complete set of diagnostic events and their default levels.
// Pattern: Declarative event catalog.
// Usage: Product packages emit registered events through diagnostics.Log.
// Related: internal/diagnostics/reporter.go, internal/diagnostics/catalog/declarations_01.go.
package catalog

import "log/slog"

type Event string

const (
	RunStarted             Event = Event(RunRunStarted)
	RunFinished            Event = Event(RunRunFinished)
	RequestStarted         Event = Event(ServerRequestStarted)
	RequestFinished        Event = Event(ServerRequestFinished)
	CompletionSaveFailed   Event = Event(ServerRequestCompletionNotSaved)
	StorageCommitFailed    Event = Event(SqliteStorageCommitFailed)
	StorageCommitSlow      Event = Event(SqliteStorageCommitSlow)
	StorageCommitted       Event = Event(SqliteStorageCommitted)
	StorageWriterWait      Event = Event(SqliteStorageWriterWait)
	StorageCapacityLow     Event = "storage_capacity_low"
	WorkspaceWait          Event = "workspace_wait"
	RuntimePhase           Event = "runtime_phase"
	SwarmPhase             Event = "swarm_phase"
	TeamInvitationPhase    Event = "team_invitation_phase"
	ControlCompleted       Event = Event(ServerapiControlCompleted)
	StreamClosed           Event = Event(ServerapiStreamClosed)
	AccessRejected         Event = Event(ServerapiHttpRejected)
	ServerListening        Event = Event(MecaServerListening)
	RotationDeferred       Event = Event(CredentialsCredentialRotationDeferred)
	UIOperationFailed      Event = Event(SessionUiOperationFailed)
	BrowserResident        Event = "browser_resident"
	BrowserLaunchFailed    Event = "browser_launch_failed"
	FolderSelectionFailed  Event = "folder_selection_failed"
	HTTPServerError        Event = "http_server_error"
	ResponseDeliveryFailed Event = "response_delivery_failed"
	DetailCacheBypassed    Event = "detail_cache_bypassed"
	ContextRepresented     Event = "context_represented"
	ProcessFailedEvent     Event = "process_failed"
	ReporterMissing        Event = "diagnostics_not_configured"
	ReporterFailed         Event = "diagnostics_output_failed"
	ReporterSummary        Event = "diagnostics_summary"
)

func Level(event Event) (slog.Level, bool) {
	switch event {
	case StorageCommitFailed, CompletionSaveFailed, HTTPServerError, ProcessFailedEvent, ReporterFailed:
		return slog.LevelError, true
	case StorageCommitSlow, StorageWriterWait, StorageCapacityLow, AccessRejected, RotationDeferred, UIOperationFailed, BrowserLaunchFailed, BrowserRuntimeCleanupFailed, FolderSelectionFailed, ResponseDeliveryFailed, ReporterMissing, DetailCacheBypassed:
		return slog.LevelWarn, true
	case RunStarted, RunFinished, RequestStarted, RequestFinished, ServerListening, ReporterSummary:
		return slog.LevelInfo, true
	case RuntimePhase, SwarmPhase, BrowserResident, StorageCommitted, ControlCompleted, StreamClosed, TeamInvitationPhase, WorkspaceWait, ContextRepresented:
		return slog.LevelDebug, true
	case "skill_loaded":
		return slog.LevelInfo, true
	case "tool_failed", "retry":
		return slog.LevelWarn, true
	case "generation_started", "generation_finished", "usage", "tool_started", "tool_succeeded", "tool_interrupted", "tool_skipped", "command_finished", "compaction_started", "compaction_finished":
		return slog.LevelDebug, true
	default:
		return slog.LevelDebug, false
	}
}

func RuntimeEvent(kind string) (Event, bool) {
	switch kind {
	case "skill_loaded", "tool_failed", "retry", "generation_started", "generation_finished", "usage", "tool_started", "tool_succeeded", "tool_interrupted", "tool_skipped", "command_finished", "compaction_started", "compaction_finished":
		return Event(kind), true
	default:
		return "", false
	}
}
