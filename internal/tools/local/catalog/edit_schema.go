// Purpose: Declare one exact replacement in one file.
// Pattern: Declarative tool schema.
// Usage: The fixed catalog includes editSpecification in its native definitions.
// Related: internal/tools/local/catalog/catalog.go, internal/tools/local/textedit/edit.go.
package catalog

import (
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

func editSpecification() Specification {
	return Specification{"edit_file", "Editing", "Replace one unique, nonempty literal match in a UTF-8 file. Use const {status, value} = await tools.read(path) and copy oldText exactly from value.text. Empty newText deletes it.", []toolapi.Parameter{
		filePath(),
		textField("old_text", "Exact current text including whitespace. Read the file first.", false),
		textField("new_text", "Replacement text. An empty string deletes the match.", true),
	}, policy.Change}
}
