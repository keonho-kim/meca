// Purpose: Collect field corrections without including rejected argument values.
// Pattern: Bounded validation result.
// Usage: Native calls and Code Mode use the same field descriptions and one-based list positions.
// Related: internal/agent/tool/arguments.go, internal/agent/run/tool_reply.go.
package tool

import (
	"fmt"
	"strings"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

type ArgumentIssue struct {
	Field    string `json:"field"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
}

type ArgumentError struct {
	Issues    []ArgumentIssue
	Truncated bool
}

func (e *ArgumentError) ErrorCode() string { return diag.InvalidArgument }

func (e *ArgumentError) Error() string {
	var out strings.Builder
	for i, issue := range e.Issues {
		if i > 0 {
			out.WriteString("; ")
		}
		fmt.Fprintf(&out, "%s: expected %s, got %s", issue.Field, issue.Expected, issue.Actual)
	}
	if e.Truncated {
		out.WriteString("; additional errors omitted")
	}
	return out.String()
}

// Leave space for all fields of a full 16-task Swarm batch, while bounding
// the number of corrections retained for oversized or unknown field lists.
func (e *ArgumentError) Add(field, expected, actual string) {
	if len(e.Issues) >= 96 {
		e.Truncated = true
		return
	}
	e.Issues = append(e.Issues, ArgumentIssue{field, expected, actual})
}

func (e *ArgumentError) Err() error {
	if len(e.Issues) == 0 {
		return nil
	}
	return &ArgumentError{Issues: e.Issues, Truncated: e.Truncated}
}

// ItemField numbers entries in the submitted list from one, like Swarm after references.
func ItemField(name string, index int) string {
	return fmt.Sprintf("%s[%d]", name, index+1)
}

func (p Parameter) Expected() string {
	if len(p.Values) > 0 {
		var choices strings.Builder
		for _, option := range p.Values {
			if choices.Len()+len(option) > 512 {
				return "one of the declared choices"
			}
			if choices.Len() > 0 {
				choices.WriteString(" | ")
			}
			choices.WriteString(option)
		}
		return choices.String()
	}
	switch p.Kind {
	case Boolean:
		return "boolean"
	case Integer:
		return fmt.Sprintf("integer %d..%d", p.Min, p.Max)
	case ObjectList, TextList, IntegerList:
		return fmt.Sprintf("array of %d..%d items", p.MinimumItems(), p.Max)
	case JSONObject:
		return fmt.Sprintf("JSON object up to %d UTF-8 bytes", p.MaxBytes)
	case SingleLineText:
		label := "visible single line"
		if p.AllowEmpty {
			label = "empty or visible single line"
		}
		return fmt.Sprintf("%s up to %d characters", label, p.Max)
	}
	text := "string"
	if !p.AllowEmpty {
		text = "nonblank string"
	}
	if p.Kind == LiteralPath {
		text += " without line breaks"
	}
	if p.MaxBytes < MaxArgumentsBytes {
		text += fmt.Sprintf(" up to %d UTF-8 bytes", p.MaxBytes)
	}
	return text
}
