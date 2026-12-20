// Purpose: Summarize collapsed targets and localized outcomes without raw command metadata.
// Pattern: Pure presentation projection.
// Usage: Formatter.Event supplies summary and full detail blocks for every completed tool.
// Related: internal/tui/transcript/events.go, internal/tui/transcript/tools.go.
package transcript

import (
	"encoding/json"
	"strings"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/rivo/uniseg"
)

func brief(text string) string {
	graphemes := uniseg.NewGraphemes(text)
	for count := 0; graphemes.Next(); count++ {
		if count == 120 {
			start, _ := graphemes.Positions()
			text = text[:start] + "…"
			break
		}
	}
	return strings.NewReplacer("\r", "", "\n", " ↵ ", "\t", " ").Replace(text)
}

func (f Formatter) toolSummary(event runrecord.Event) string {
	args, err := tool.DisplayArgs(event.Call.Arguments)
	return f.toolSummaryWithArguments(event, args, err)
}

func (f Formatter) toolSummaryWithArguments(event runrecord.Event, args tool.DisplayArguments, argsErr error) string {
	status := ""
	switch event.ToolPhase() {
	case runrecord.ToolRunning:
		status = "Running"
	case runrecord.ToolPending:
		status = "Waiting to execute"
	case runrecord.ToolSucceeded:
		status = "Completed"
	case runrecord.ToolFailed:
		status = "Failed"
	case runrecord.ToolInterrupted:
		status = "Interrupted"
	case runrecord.ToolSkipped:
		status = "Skipped"
	}

	commandStatus, commandSummary := "", ""
	if event.ToolPhase() != runrecord.ToolSkipped && (event.Call.Name == "execute_command" || event.Call.Name == "wait_command" || event.Call.Name == "cancel_command") {
		var fields map[string]json.RawMessage
		if event.Operation != nil && event.Operation.Process != nil {
			p := event.Operation.Process
			commandStatus = processLabel(event.Kind, p.Status, &p.ExitCode)
		} else if json.Unmarshal(event.Output, &fields) == nil {
			commandStatus = processStatus(event.Kind, fields)
		}
		if commandOriginalUnavailable(event) {
			commandStatus = "Command output unavailable"
		}
		if commandStatus != "" {
			status = commandStatus
			commandSummary = f.processSummary(event, fields)
		}
	}
	text := "\n  " + f.toolLabel(event) + " · " + f.Language.Text(status) + " · " + f.Language.Text("Collapsed") + "\n"
	if argsErr == nil {
		target := args.Path
		if args.CommandID != "" {
			target = args.CommandID
		}
		if args.Command != "" {
			target = args.Command
		}
		if args.CommandID != "" && event.Operation != nil && event.Operation.Process != nil && event.Operation.Process.Command != "" {
			target = event.Operation.Process.Command
		}
		if len(args.Paths) > 0 {
			target = args.Paths[0]
			if len(args.Paths) > 1 {
				target += f.Language.Format(" and %d more", len(args.Paths)-1)
			}
		}
		if target != "" {
			text += indentTool(brief(f.Redact(target)))
		}
	}
	var output struct {
		Format        string
		Width, Height int
		Changed       *bool
		Created       []string
		SizeBytes     *int `json:"size_bytes"`
	}
	result := event.Text
	if event.Kind == "tool_started" || event.Kind == "tool_waiting" {
		result = ""
	}
	if commandStatus != "" {
		result = commandSummary
	} else if json.Unmarshal(event.Output, &output) == nil {
		switch {
		case event.Kind == "tool_succeeded" && event.Call.Name == "view_image" && output.Width > 0 && output.Height > 0:
			result = f.Language.Format("%s · %d × %d", strings.ToUpper(output.Format), output.Width, output.Height)
		case event.Kind == "tool_succeeded" && output.Changed != nil && !*output.Changed:
			result = f.Language.Text("No changes")
		case event.Kind == "tool_succeeded" && len(output.Created) > 0:
			result = f.Language.Format("Created %d directories", len(output.Created))
		case event.Kind == "tool_succeeded" && output.SizeBytes != nil:
			result = f.Language.Format("%d bytes", *output.SizeBytes)
		}
	}
	if result != "" {
		text += indentTool(brief(f.Redact(result)))
	}
	return text
}
