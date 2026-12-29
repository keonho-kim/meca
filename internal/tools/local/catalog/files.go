// Purpose: Keep file changes and image inspection together with their public results.
// Pattern: Native action definitions.
// Usage: buildSpecifications registers these operations for workspace executors.
// Related: internal/tools/local/catalog/inspection.go, internal/tools/local/catalog/catalog.go.
package catalog

import (
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

func fileSpecifications() []operation {
	path, changed := tool.Field("path", "string"), tool.Field("changed", "boolean")
	written := tool.RecordShape(path, changed, tool.Field("lineCount", "number"), tool.Field("characters", "number")).Result()
	return []operation{
		{"Viewing image", tool.Definition{
			Name: "view_image", Effect: policy.Read,
			Detail:     "View local pixels on the next turn. Detect PNG/APNG, JPEG, WebP, GIF, BMP and TIFF by content. Only the first frame or page is shown.",
			Parameters: []tool.Parameter{filePath()}, Returns: tool.ResultShape{Type: "never"},
		}},
		{"Creating", tool.Definition{
			Name: "create_directory", Effect: policy.Change,
			Detail:     "Create a directory and missing parents. An existing directory succeeds without changes.",
			Parameters: []tool.Parameter{filePath()}, Returns: tool.RecordShape(path, changed).Result(),
		}},
		{"Writing", tool.Definition{
			Name: "write_file", Effect: policy.Change,
			Description: "Write creates parents. Read before replacing.",
			Detail:      "Write one UTF-8 file exactly as supplied. If changed, read again and reconcile.",
			Parameters:  []tool.Parameter{filePath(), textField("content", "Complete UTF-8 text including any final newline.", true)},
			Returns:     written,
		}},
		{"Patching", tool.Definition{
			Name: "patch_file", Effect: policy.Change,
			Description: `Patch diff:"@@\n context\n-old\n+new" for lines, "@@ text\n-old\n+new" for one phrase, @@ EOF to append.`,
			Detail:      "Modify one file atomically. Text to replace must be unique.",
			Parameters:  []tool.Parameter{filePath(), textField("diff", "Exact fragment or line hunks.", false)},
			Returns:     written,
		}},
	}
}
