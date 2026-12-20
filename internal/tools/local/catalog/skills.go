// Purpose: Declare metadata discovery, instruction reads and confined skill reference tools.
// Pattern: Declarative native tool contracts.
// Usage: The fixed local catalog includes these definitions in every execution mode.
// Related: internal/tools/local/skills.go, internal/skills/reader.go.
package catalog

import (
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

func skillSpecifications() []Specification {
	return []Specification{
		{"search_skills", "Searching skills", "Search skills and references, or omit query for the catalog.", []toolapi.Parameter{
			{Name: "query", Description: "Technical keywords. Prefer English for bundled guides.", Kind: toolapi.Text, MaxBytes: 256},
			{Name: "cursor", Description: "Catalog next_cursor. Omit query.", Kind: toolapi.Text, MaxBytes: 64},
		}, policy.Read},
		{"load_skill", "Reading skill", "Load a skill by ID or path. Manual-only skills require a user #mention.", []toolapi.Parameter{
			{Name: "skill", Description: "Skill ID, name, or path such as ./guide/SKILL.md.", Kind: toolapi.LiteralPath, Required: true, MaxBytes: 4096},
		}, policy.Read},
		{"read_skill_file", "Reading skill reference", "Read one reference by skill ID and relative path. Use its next_cursor to continue.", []toolapi.Parameter{
			{Name: "id", Description: "Skill ID from search, list or load.", Kind: toolapi.Text, Required: true, MaxBytes: 512},
			{Name: "path", Description: "Resource path within the skill.", Kind: toolapi.LiteralPath, Required: true, MaxBytes: 4096},
			pageCursor(),
		}, policy.Read},
	}
}
