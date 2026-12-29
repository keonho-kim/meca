// Purpose: Present tool targets and commands without repeating file bodies.
// Pattern: Pure presentation projection.
// Usage: ToolBlock and Event render display parameters without repeating source bodies.
// Related: internal/tui/transcript/tools.go, internal/tui/transcript/file_results.go.
package transcript

import (
	"fmt"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

func (f Formatter) displayArguments(args tool.DisplayArguments) string {
	var text strings.Builder
	for _, field := range []struct{ value, label string }{{args.Code, "Code"}, {args.Path, "Path"}, {args.Command, "Command"}, {args.CommandID, "Command ID"}} {
		if field.value != "" {
			text.WriteString(indentTool(f.Language.Text(field.label) + ": " + f.Redact(field.value)))
		}
	}
	if args.WaitSeconds != nil {
		text.WriteString(indentTool(f.Language.Text("Wait seconds") + ": " + fmt.Sprint(*args.WaitSeconds)))
	}
	for _, path := range args.Paths {
		text.WriteString(indentTool(f.Language.Text("Path") + ": " + f.Redact(path)))
	}
	return text.String()
}
