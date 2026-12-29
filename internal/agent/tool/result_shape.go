// Purpose: Derive the model's result outline and TS7 declaration from one value contract.
// Pattern: Immutable catalog projection.
// Usage: Tool owners describe the value and statuses once, including page metadata.
// Related: internal/agent/tool/schema.go, internal/tools/codemode/catalog.go.
package tool

import "strings"

// ResultShape keeps the exact type and the fields visible after await together.
type ResultShape struct {
	Type, Outline, Declaration string
}

// ValueShape describes the payload before the runtime wraps it in a result.
type ValueShape struct {
	Type, Fields string
}

type ValueField struct {
	Name, Type string
}

func Field(name, typ string) ValueField { return ValueField{Name: name, Type: typ} }

func RecordShape(fields ...ValueField) ValueShape {
	var body, names strings.Builder
	body.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			body.WriteByte(';')
			names.WriteByte(',')
		}
		body.WriteString(f.Name)
		body.WriteByte(':')
		body.WriteString(f.Type)
		names.WriteString(f.Name)
	}
	body.WriteByte('}')
	return ValueShape{body.String(), names.String()}
}

func (v ValueShape) Result() ResultShape { return v.Status("") }

// Status accepts the declared status union, defaulting to the success status.
func (v ValueShape) Status(status string) ResultShape { return v.wrap("", status) }

func (v ValueShape) Page(item, status string) ResultShape { return v.wrap(item, status) }

func (v ValueShape) wrap(item, status string) ResultShape {
	generic, args := "ToolResult", v.Type
	fields := v.Fields
	if item != "" {
		generic = "Page"
		args += "," + item
		if fields != "" {
			fields += ",truncated,nextCursor"
		}
	}
	state := "status"
	if status != "" {
		args += "," + status
		state += ":" + status
	}
	payload := v.Type
	if fields != "" {
		payload = "{" + fields + "}"
	}
	return ResultShape{Type: generic + "<" + args + ">", Outline: "{" + state + ",value:" + payload + "}"}
}

// WithDeclaration carries any named types used by this result.
func (s ResultShape) WithDeclaration(types string) ResultShape {
	s.Declaration = types
	return s
}

// Or keeps state-dependent fields scoped to the matching branch.
func (s ResultShape) Or(other ResultShape) ResultShape {
	s.Type += "|" + other.Type
	s.Outline += "|" + other.Outline
	if s.Declaration != other.Declaration {
		s.Declaration += other.Declaration
	}
	return s
}

func EntriesPage(item string) ResultShape {
	v := ValueShape{Type: "Entries<" + item + ">", Fields: "entries:" + item + "[]"}
	return v.Page(item, "")
}
