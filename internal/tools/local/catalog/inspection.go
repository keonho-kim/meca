// Purpose: Identify independent local reads and declare file and directory inspection arguments.
// Pattern: Tool schema.
// Usage: buildSpecifications includes these operations in the local catalog.
// Related: internal/tools/local/inspection.go, internal/tools/local/prepare.go.
package catalog

import (
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

// ParallelRead excludes browser sessions and the image decoder, which have
// separate admission rules. Unknown tools must use their owning executor.
func ParallelRead(name string) bool {
	spec := specification(name)
	return spec != nil && spec.Effect == policy.Read && name != "view_image" && !tool.IsBrowserTool(name)
}

func pageCursor() tool.Parameter {
	return tool.Parameter{Name: "cursor", Kind: tool.Text, MaxBytes: 64, Description: "For a new script only, resume with the last value.nextCursor."}
}

func inspectionSpecifications() []operation {
	cursor := pageCursor()
	path := filePath()
	path.Required, path.AllowEmpty = false, true
	number := func(name string, min, max int) tool.Parameter {
		return tool.Parameter{Name: name, Kind: tool.Integer, Min: min, Max: max}
	}
	return []operation{
		{"Searching", tool.Definition{
			Name: "search_project", Effect: policy.Read,
			Description: "Case-sensitive text or syntax with language. Entries have path, line, text.",
			Detail:      "Use ripgrep or ast-grep. Results contain masked excerpts. Narrow the query or path when truncated.",
			Returns:     tool.RecordShape(tool.Field("entries", "{path:string;line:number;text:string}[]"), tool.Field("truncated", "boolean")).Result(),
			Parameters: []tool.Parameter{
				{Name: "query", Kind: tool.Text, Required: true, MaxBytes: 32 << 10, Description: "Literal text or an ast-grep pattern."},
				{Name: "path", Kind: tool.LiteralPath, MaxBytes: 4096, Description: "One project file or directory. Defaults to the project root."},
				{Name: "language", Kind: tool.Text, MaxBytes: 64, Description: "An ast-grep language for syntax matching."},
			},
		}},
		{"Reading", tool.Definition{
			Name: "read_file", Effect: policy.Read,
			Description: "Read UTF-8. Lines start at 1. Use startLine:-N for the tail.",
			Detail:      "Line ranges are inclusive. Use a negative startLine alone. Iterate the result to continue the selected range.",
			Returns:     tool.RecordShape(tool.Field("text", "string"), tool.Field("path", "string")).Page("string", `"ok"|"missing"|"binary"|"changed"|"not_file"`),
			Parameters:  []tool.Parameter{filePath(), number("start_line", -(1<<31 - 1), 1<<31-1), number("end_line", 1, 1<<31-1), cursor},
		}},
		{"Listing", tool.Definition{
			Name: "list_directory", Effect: policy.Read,
			Description: "List directory entries with name and directory.",
			Detail:      "Defaults to the project root and 100 entries. Iterate the result for all entries.",
			Returns:     tool.RecordShape(tool.Field("entries", "DirectoryEntry[]"), tool.Field("path", "string")).Page("DirectoryEntry", `"ok"|"missing"|"changed"`),
			Parameters:  []tool.Parameter{path, cursor, number("limit", 1, 1000)},
		}},
	}
}
