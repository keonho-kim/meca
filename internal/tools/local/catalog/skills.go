// Purpose: Declare metadata discovery, instruction reads and confined skill reference tools.
// Pattern: Declarative native tool contracts.
// Usage: The fixed local catalog includes these definitions in every execution mode.
// Related: internal/tools/local/skills.go, internal/skills/reader.go.
package catalog

import (
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

func skillSpecifications() []operation {
	return []operation{
		{"Searching skills", toolapi.Definition{
			Name: "search_skills", Effect: policy.Read,
			Description: "Omit query to list skills.",
			Detail:      "Search skills and references by keyword.",
			Returns:     toolapi.EntriesPage("SkillMatch").WithDeclaration("type SkillMatch={id:string;path:string;title:string;excerpt:string;manualOnly?:boolean};\n"),
			Parameters: []toolapi.Parameter{
				{Name: "query", Description: "Technical keywords. Prefer English for bundled guides.", Kind: toolapi.Text, MaxBytes: 256},
				{Name: "cursor", Description: "Catalog value.nextCursor. Omit query.", Kind: toolapi.Text, MaxBytes: 64},
			},
		}},
		{"Reading skill", toolapi.Definition{
			Name: "load_skill", Effect: policy.Read,
			Description: "Load by id or ./path for the next decision.",
			Detail:      "Activate a guide for this request. Manual-only skills require a user $mention.",
			Returns:     toolapi.RecordShape(toolapi.Field("id", "string"), toolapi.Field("name", "string")).Result(),
			Parameters: []toolapi.Parameter{
				{Name: "skill", Description: "Skill ID, name, or path such as ./guide/SKILL.md.", Kind: toolapi.LiteralPath, Required: true, MaxBytes: 4096},
			},
		}},
		{"Reading skill reference", toolapi.Definition{
			Name: "read_skill_file", Effect: policy.Read,
			Detail:  "Read a reference by skill ID and relative path. Use value.text or iterate all lines.",
			Returns: toolapi.RecordShape(toolapi.Field("text", "string"), toolapi.Field("mediaType", "string"), toolapi.Field("binary?", "boolean"), toolapi.Field("width?", "number"), toolapi.Field("height?", "number")).Page("string", ""),
			Parameters: []toolapi.Parameter{
				{Name: "id", Description: "Skill ID from search, list or load.", Kind: toolapi.Text, Required: true, MaxBytes: 512},
				{Name: "path", Description: "Resource path within the skill.", Kind: toolapi.LiteralPath, Required: true, MaxBytes: 4096},
				pageCursor(),
			},
		}},
	}
}
