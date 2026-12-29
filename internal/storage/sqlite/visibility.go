// Purpose: Classify committed events for the visible conversation timeline.
// Pattern: Pure journal projection.
// Usage: Event writers use current visibility; the schema-29 backfill retains its frozen revision.
// Related: internal/storage/sqlite/messages.go, internal/storage/sqlite/events.go, internal/storage/sqlite/migration_steps.go.
package sqlite

import (
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

// Keep this set frozen with the 29.visible_timeline revision. New event kinds
// require a new revision that backfills already committed records.
var visibleEventKindsV29 = [...]string{
	"thinking", "progress", "skill_loaded", "compaction_finished", "tool_succeeded", "tool_failed",
	"tool_interrupted", "denied", "command_finished", "run_checkpoint", "team_message", "team_progress",
	"team_work", "team_discussion", "team_notice", "team_reference",
}

func visibleEvent(event *runrecord.Event) bool {
	if event == nil {
		return false
	}
	switch event.Kind {
	case "thinking", "progress", "skill_loaded", "compaction_finished", "tool_succeeded", "tool_failed",
		"tool_interrupted", "tool_skipped", "command_finished", "run_checkpoint", "team_message", "team_progress",
		"team_work", "team_discussion", "team_notice", "team_reference":
		return true
	}
	return false
}
