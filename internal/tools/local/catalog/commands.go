// Purpose: Declare command execution and owned-run inspection contracts.
// Pattern: Declarative tool contracts.
// Usage: The immutable catalog appends these command lifecycle definitions.
// Related: internal/tools/local/catalog/catalog.go, internal/tools/local/commands.go.
package catalog

import (
	"runtime"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

func commandShape() toolapi.ResultShape {
	streams := toolapi.RecordShape(toolapi.Field("id", "string"), toolapi.Field("stdout", "string"), toolapi.Field("stderr", "string"))
	state := toolapi.Field("state", `"exited"|"interrupted"|"timeout"|"execution_failed"`)
	exit := toolapi.Field("exitCode", "number")
	done := toolapi.RecordShape(state, exit)
	const details = `{started?:boolean;blocking?:boolean;truncated?:boolean;outputUnavailable?:boolean;outputPending?:boolean;stdoutPath?:string;stderrPath?:string}`
	const active = `{state:"running"|"waiting";exitCode?:never}`
	value := toolapi.ValueShape{Type: "CommandValue", Fields: streams.Fields + "," + state.Name + "," + exit.Name + "?"}
	return value.Result().WithDeclaration("type CommandValue=" + streams.Type + "&" + details + "&(" + active + "|" + done.Type + ");\n")
}

func commandWait(description string) toolapi.Parameter {
	return toolapi.Parameter{Name: "wait_seconds", Description: description, Kind: toolapi.Integer, Max: 86400}
}

func commandSpecifications() []operation {
	shell, example := "POSIX", "pwd"
	if runtime.GOOS == "windows" {
		shell, example = "PowerShell", "Get-Location"
	}
	command := commandShape()
	id := toolapi.Parameter{Name: "command_id", Description: "Use value.id from run or a key of value from list. Never an OS PID.", Kind: toolapi.Text, Required: true, MaxBytes: 128}
	return []operation{
		{"Running", toolapi.Definition{
			Name: "execute_command", Effect: policy.Command, Returns: command,
			Description: shell + " in project_root. Prefer file actions for edits. Check value.exitCode on exit. Service runs temporary servers without workspace writes.",
			Example:     "const {status,value}=await " + toolapi.NativeCall("execute_command", `command:"`+example+`"`) + "; return [status,value.exitCode,value.stdout,value.stderr];",
			Parameters: []toolapi.Parameter{
				textField("command", "Complete "+shell+" command. Quote literal paths.", false),
				{Name: "stdin", Kind: toolapi.Text, AllowEmpty: true, MaxBytes: toolapi.MaxArgumentsBytes, Description: "Text to send to standard input."},
				{Name: "service", Kind: toolapi.Boolean, Description: "Background returns immediately. Stop temporary services by id."},
				commandWait("Initial observation only. Zero returns immediately. Omit for the default window."),
			},
		}},
		{"Listing commands", toolapi.Definition{
			Name: "list_command_runs", Effect: policy.ProcessControl,
			Detail:  "List active and kept commands in this session, including results awaiting collection. Does not inspect system processes or consume results.",
			Returns: toolapi.ValueShape{Type: "Record<string,{command:string;state:string;kept?:boolean;exitCode?:number}>"}.Result(),
		}},
		{"Waiting for command", toolapi.Definition{
			Name: "wait_command", Effect: policy.ProcessControl, Returns: command,
			Detail:     "Wait for exit or use status to inspect immediately. If value.blocking is true, a peer needs the workspace. Stop temporary servers by ID.",
			Parameters: []toolapi.Parameter{id, commandWait("Omit to wait for exit. Zero inspects immediately. Expiration does not stop the command.")},
		}},
		{"Keeping command", toolapi.Definition{
			Name: "keep_command", Effect: policy.ProcessControl,
			Description: "Keep only on request.",
			Detail:      "Keep a running service until session close. Output capture ends at handoff. Use stop to end it.",
			Parameters:  []toolapi.Parameter{id},
			Returns:     toolapi.RecordShape(toolapi.Field("id", "string"), toolapi.Field("state", `"running"`), toolapi.Field("kept", "true")).Result(),
		}},
		{"Cancelling command", toolapi.Definition{
			Name: "cancel_command", Effect: policy.ProcessControl, Returns: command,
			Detail:     "Cancel an owned command and its ordinary child process group. Wait for cleanup and return actual status and partial output. Completed commands return their recorded result. Changes remain.",
			Parameters: []toolapi.Parameter{id},
		}},
	}
}
