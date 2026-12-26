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
	return spec.Name != "" && spec.Effect == policy.Read && name != "view_image" && !tool.IsBrowserTool(name)
}

func pageCursor() tool.Parameter {
	return tool.Parameter{Name: "cursor", Kind: tool.Text, MaxBytes: 64, Description: "For a new script only, resume with the last value.nextCursor."}
}

func inspectionSpecifications() []Specification {
	cursor := pageCursor()
	path := filePath()
	path.Required, path.AllowEmpty = false, true
	number := func(name string, min, max int) tool.Parameter {
		return tool.Parameter{Name: name, Kind: tool.Integer, Min: min, Max: max}
	}
	return []Specification{
		{"read_file", "Reading", "Read one UTF-8 file. A missing path returns status=missing without throwing. Line ranges are one-based and inclusive. Use startLine:-N alone to read the last N lines. Iterate the result for lines within the range.", []tool.Parameter{
			filePath(), number("start_line", -(1<<31 - 1), 1<<31-1), number("end_line", 1, 1<<31-1), cursor,
		}, policy.Read},
		{"list_directory", "Listing", "List one directory (default project root, 100 entries). A missing directory returns status=missing. Iterate the result for all entries.", []tool.Parameter{path, cursor, number("limit", 1, 1000)}, policy.Read},
	}
}
