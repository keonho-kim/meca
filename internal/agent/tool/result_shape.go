// Purpose: Describe result fields once for TS7 declarations and the compact tool index.
// Pattern: Immutable projections built by native catalogs.
// Usage: Values and pages share field names, while TS7 retains the complete status and item types.
// Related: internal/tools/local/catalog/results.go, internal/tools/codemode/catalog.go.
package tool

import "strings"

// ResultShape holds the complete compiler type and the most useful access paths.
// A complex discriminated union can supply its exact type alone.
type ResultShape struct {
	Type, Access string
}

// ValueField is a public result property, not an input parameter.
type ValueField struct {
	Name, Type string
}

// RecordShape constructs the underlying record and its qualified access paths.
func RecordShape(fields ...ValueField) ResultShape {
	var body, paths strings.Builder
	body.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			body.WriteByte(';')
			paths.WriteByte(' ')
		}
		body.WriteString(f.Name)
		body.WriteByte(':')
		body.WriteString(f.Type)
		paths.WriteString("value.")
		paths.WriteString(f.Name)
	}
	body.WriteByte('}')
	return ResultShape{body.String(), paths.String()}
}

// With retains extra TypeScript detail for exact lookup and checking.
func (s ResultShape) With(extra string) ResultShape {
	s.Type += " & " + extra
	return s
}

func (s ResultShape) Result() ResultShape {
	s.Type = "ToolResult<" + s.Type + ">"
	return s
}

func (s ResultShape) Page(item, status string) ResultShape {
	s.Type = "Page<" + s.Type + "," + item
	if status != "" {
		s.Type += "," + status
		s.Access += " status:" + status
	}
	s.Type += ">"
	return s
}

func EntriesPage(item string) ResultShape {
	return RecordShape(ValueField{"entries", item + "[]"}).Page(item, "")
}
