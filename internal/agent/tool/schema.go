// Purpose: Declare native tool parameter types and fixed tool definitions.
// Pattern: Tool schema.
// Usage: Catalogs and executor adapters copy definitions before lending them to model consumers.
// Related: internal/agent/tool/arguments.go, internal/tools/local/catalog/catalog.go, internal/host/catalog.go.

package tool

import (
	"slices"

	"github.com/keonho-kim/meca/internal/policy"
)

// ParameterKind is the accepted type of one field in a complete argument object.
type ParameterKind string

const (
	Text           ParameterKind = "text"
	SingleLineText ParameterKind = "single_line_text"
	TextList       ParameterKind = "text_list"
	LiteralPath    ParameterKind = "literal_path"
	JSONObject     ParameterKind = "json_object"
	ObjectList     ParameterKind = "object_list"
	IntegerList    ParameterKind = "integer_list"
	Integer        ParameterKind = "integer"
	Boolean        ParameterKind = "boolean"
)

// ItemType names a native object-list element. Its fields still come from
// the validated parameter. Constraint can narrow a live combination of fields.
type ItemType struct {
	Name, Constraint string
}

type Parameter struct {
	Item                 *ItemType `json:"-"`
	Fields               []Parameter
	Values               []string
	Name, Description    string
	Kind                 ParameterKind
	Required, AllowEmpty bool
	// Min bounds native integers. Max limits the number, item count or character count.
	Min      int `json:"-"`
	Max      int
	MaxBytes int
	MinItems int `json:"-"`
}

func (p Parameter) MinimumItems() int {
	if p.AllowEmpty || p.MinItems > 0 {
		return p.MinItems
	}
	return 1
}

type Definition struct {
	Name, Description string
	// Native marks built-in contracts for Code Mode. External catalogs cannot supply it.
	Native bool `json:"-"`
	Effect policy.Effect
	// Native type annotations never cross an external registration boundary.
	ArgumentType string      `json:"-"`
	Returns      ResultShape `json:"-"`
	// Detail is shown on lookup. Example is an executable use of this action.
	Detail, Example string `json:"-"`
	Parameters      []Parameter
}

// Clone owns nested parameter fields and enum values independently of the source.
func (d Definition) Clone() Definition {
	d.Parameters = cloneParameters(d.Parameters)
	return d
}

// AppendDefinitions adds request-owned copies without exposing shared schemas.
func AppendDefinitions(dst, src []Definition) []Definition {
	dst = slices.Grow(dst, len(src))
	for i := range src {
		dst = append(dst, src[i].Clone())
	}
	return dst
}

func cloneParameters(parameters []Parameter) []Parameter {
	copy := slices.Clone(parameters)
	for i := range copy {
		copy[i].Fields = cloneParameters(copy[i].Fields)
		copy[i].Values = slices.Clone(copy[i].Values)
		if copy[i].Item != nil {
			item := *copy[i].Item
			copy[i].Item = &item
		}
	}
	return copy
}
