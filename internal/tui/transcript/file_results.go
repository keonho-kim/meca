// Purpose: Describe applied file operations, line ranges and actual changed content.
// Pattern: Pure presentation projection.
// Usage: Tool result dispatch supplies the event and immutable result bytes.
// Related: internal/tui/transcript/details.go, internal/agent/tool/execution.go.
package transcript

import (
	"encoding/json"
	"fmt"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

func lineRange(first, last int) string {
	if first == last || last < first {
		return fmt.Sprint(first)
	}
	return fmt.Sprintf("%d–%d", first, last)
}

func (f Formatter) fileOutput(event runrecord.Event, body []byte) toolOutput {
	var result struct {
		Created []string
		Changed *bool
		Lines   []tool.LineChange
	}
	if json.Unmarshal(body, &result) != nil || result.Changed == nil {
		return toolOutput{}
	}
	if event.Call.Name == "create_directory" {
		if len(result.Created) == 0 {
			if event.Kind != "tool_succeeded" {
				return toolOutput{}
			}
			return toolOutput{text: indentTool(f.Language.Text("Requested directories already exist"))}
		}
		text := indentTool(f.Language.Format("Created %d directories (including parents)", len(result.Created)))
		if event.Kind != "tool_succeeded" {
			text = f.resultSummary(event) + indentTool(f.Language.Format("Created before interruption: %d directories", len(result.Created)))
		}
		for _, path := range result.Created {
			text += indentTool(f.Redact(path))
		}
		return toolOutput{text: text}
	}
	if event.Kind != "tool_succeeded" {
		return toolOutput{}
	}
	if !*result.Changed {
		return toolOutput{text: indentTool(f.Language.Text("No changes"))}
	}
	label := map[string]string{"write_file": "File saved", "edit_file": "Edited", "append_file": "Edited", "patch_file": "Edited"}[event.Call.Name]
	if event.Operation != nil {
		for _, change := range event.Operation.Changes {
			if change.BeforeDigest != "" && change.BeforeDigest == change.AfterDigest {
				label = "No changes"
			}
			if event.Call.Name == "write_file" && change.BeforeDigest == "missing" {
				label = "File created"
			}
		}
	}
	text := indentTool(f.Language.Text(label))
	for _, lines := range result.Lines {
		if lines.OldStartLine > 0 {
			old := lineRange(lines.OldStartLine, lines.OldEndLine)
			if lines.Removed {
				text += indentTool(f.Language.Text("Removed lines: ") + old)
			} else if lines.NewStartLine > 0 {
				text += indentTool(f.Language.Format("Lines %s → %s", old, lineRange(lines.NewStartLine, lines.NewEndLine)))
			}
		}
	}
	output := toolOutput{text: text}
	if event.ChangePreview != "" {
		preview := renderChangePreview(f.Redact(event.ChangePreview), f.Language)
		output.text += "\n" + indentTool(f.Language.Text("Changes"))
		for _, change := range preview.changes {
			change.Start += len(output.text)
			change.End += len(output.text)
			output.changes = append(output.changes, change)
		}
		output.text += preview.text
	}
	return output
}
