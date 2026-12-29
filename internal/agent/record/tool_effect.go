// Purpose: Derive compact user-visible results from committed execution facts.
// Pattern: Pure projection shared by live output, history and both user interfaces.
// Usage: DisplayEffect never parses scripts, model text or private tool output.
// Related: internal/agent/tool/execution.go, internal/serverapi/event_content.go.
package record

import (
	"strconv"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

func (e Event) DisplayEffect() tool.Effect {
	if e.Call == nil {
		return tool.Effect{}
	}
	if e.Effect != nil && (e.Kind == "tool_succeeded" || e.Kind == "command_finished") {
		return *e.Effect
	}
	// The invocation returned a running process. Its historical effect is
	// a launch, while live process status is owned by command activity.
	if e.Kind == "tool_succeeded" && e.ToolPhase() == ToolRunning {
		return tool.Effect{Kind: "processStarted"}
	}
	if e.ToolPhase() != ToolSucceeded {
		return tool.Effect{}
	}
	op := e.Operation
	effect := tool.Effect{}
	switch e.Call.Name {
	case "codemode":
		if h := e.History; h != nil && h.Reads+h.Lists > 0 && h.Failed == 0 {
			effect.Kind = "historyRead"
			effect.Count = uint32(h.Reads + h.Lists)
		}
	case "read_file":
		effect.Kind = "fileRead"
	case "list_directory":
		effect.Kind = "directoryRead"
	case "write_file", "patch_file", "edit_file", "append_file":
		if op != nil {
			switch {
			case len(op.Changes) == 0:
				effect.Kind = "unchanged"
			case op.Changes[0].BeforeDigest == "missing":
				effect.Kind = "fileCreated"
			default:
				effect.Kind = "fileUpdated"
			}
		}
	case "create_directory":
		if op != nil {
			if len(op.Changes) > 0 {
				effect.Kind = "directoryCreated"
				effect.Count = uint32(len(op.Changes))
			} else {
				effect.Kind = "unchanged"
			}
		}
	case "view_image":
		effect.Kind = "imageViewed"
	case tool.WebFetch:
		effect.Kind = "pageFetched"
	case tool.BrowserInspect:
		effect.Kind = "pageInspected"
	case tool.Desktop:
		effect.Kind = "desktopAction"
	case tool.BrowserAction:
		effect.Kind = "browserAction"
	case "search_skills":
		effect.Kind = "skillSearch"
	case "read_skill_file":
		effect.Kind = "skillRead"
	case "load_skill":
		effect.Kind = "skillRead"
		if e.Skill != nil {
			effect.Kind = "skillLoaded"
			effect.Target = e.Skill.Name
		}
	case "list_command_runs":
		effect.Kind = "processList"
	case "keep_command":
		effect.Kind = "kept"
	case "cancel_command":
		effect.Kind = "cancelRequested"
	case "execute_command", "wait_command":
		if op != nil && op.Process != nil {
			proc := op.Process
			if proc.Status == "exited" && proc.ExitCode != 0 {
				effect.Kind = "nonzero"
				effect.Target = strconv.Itoa(proc.ExitCode)
			}
			if proc.Status == "interrupted" {
				effect.Kind = "processInterrupted"
			}
		}
	case "read_team_messages":
		effect.Kind = "messagesRead"
	case "list_team_members":
		effect.Kind = "membersRead"
	case "discuss":
		effect.Kind = "published"
	case "delegate":
		effect.Kind = "assigned"
	case "resume_task":
		effect.Kind = "resumeAccepted"
	case "stop":
		effect.Kind = "stopAccepted"
	case "wait":
		effect.Kind = "teamWait"
	case "swarm_wait":
		effect.Kind = "awaiting"
	}
	return effect
}
