// Purpose: Declare command execution and owned-run inspection contracts.
// Pattern: Declarative tool contracts.
// Usage: The immutable catalog appends these command lifecycle definitions.
// Related: internal/tools/local/catalog/catalog.go, internal/tools/local/commands.go.
package catalog

import (
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

const commandDescription = "Each POSIX command starts in project_root. Use cd within that command. Background returns immediately. Use service for temporary servers without workspace writes. Keep only on request."

func commandWait(description string) toolapi.Parameter {
	return toolapi.Parameter{Name: "wait_seconds", Description: description, Kind: toolapi.Integer, Max: 86400}
}

func commandSpecifications() []Specification {
	id := toolapi.Parameter{Name: "command_id", Description: "Use value.id from shell or a key of value from the command list. Never an OS PID.", Kind: toolapi.Text, Required: true, MaxBytes: 128}
	wait := commandWait("Omit to wait for exit. Zero inspects immediately. Expiration returns the pending state without stopping the command.")
	return []Specification{
		{"list_command_runs", "Listing commands", "List active and kept commands in this session: including completed results awaiting collection. Does not inspect system processes or consume results.", nil, policy.ProcessControl},
		{"wait_command", "Waiting for command", "Wait for finite work. If blocking is true, a peer needs the workspace. Stop temporary servers by ID.", []toolapi.Parameter{id, wait}, policy.ProcessControl},
		{"keep_command", "Keeping command", "Keep a running service until session close only on user request. Output capture ends at handoff. Use the stop action to end it.", []toolapi.Parameter{id}, policy.ProcessControl},
		{"cancel_command", "Cancelling command", "Cancel an owned command and its ordinary child process group, wait for cleanup, and return actual status and partial output. A command already finished returns its recorded result. Cancellation does not undo changes.", []toolapi.Parameter{id}, policy.ProcessControl},
	}
}
