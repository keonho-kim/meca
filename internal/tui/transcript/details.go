// Purpose: Dispatch tool result presentation without exposing raw protocol objects.
// Pattern: Tool-specific presentation projection.
// Usage: ToolBlock and Event use the same projection for live and restored records.
// Related: internal/tui/transcript/file_results.go, internal/tui/transcript/process_result.go.
package transcript

import (
	"encoding/json"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

type toolOutput struct {
	text           string
	changes        []viewport.ChangeRange
	failureHandled bool
}

func (f Formatter) output(event runrecord.Event) toolOutput {
	body := event.Output
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || fields == nil {
		return toolOutput{text: f.resultSummary(event)}
	}
	var output toolOutput
	switch event.Call.Name {
	case "view_image":
		output = f.imageOutput(event, body)
	case "execute_command", "wait_command", "cancel_command":
		output = f.processOutput(event, fields)
	case "list_command_runs":
		output = f.commandList(body)
	case "write_file", "edit_file", "append_file", "patch_file", "create_directory":
		output = f.fileOutput(event, body)
	}
	if output.text == "" {
		output.text = f.resultSummary(event)
	}
	for _, key := range []string{"Truncated", "truncated", "more"} {
		var more bool
		if json.Unmarshal(fields[key], &more) == nil && more {
			output.text += indentTool(f.Language.Text("[Partial results shown]"))
			break
		}
	}
	return output
}

func (f Formatter) resultSummary(event runrecord.Event) string {
	if event.Text != "" {
		return indentTool(f.Redact(event.Text))
	}
	return indentTool(f.Language.Text("No summary · original result preserved in conversation history"))
}
