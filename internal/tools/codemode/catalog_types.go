// Purpose: Render TypeScript input shapes from the native parameter contract.
// Pattern: Pure catalog projection.
// Usage: Definition writes signatures after their generated input documentation.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/catalog_documentation.go, internal/agent/tool/schema.go.
package codemode

import (
	"encoding/json"
	"strconv"
	"strings"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func parameterType(kind toolapi.ParameterKind) string {
	switch kind {
	case toolapi.JSONObject:
		return "Record<string, unknown>"
	case toolapi.Boolean:
		return "boolean"
	case toolapi.Integer:
		return "number"
	case toolapi.IntegerList:
		return "number[]"
	case toolapi.TextList:
		return "string[]"
	case toolapi.ObjectList:
		return "object[]"
	default:
		return "string"
	}
}

// JavaScript property access must also work for app names starting with a digit.
func isIdentifier(name string) bool {
	for i, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return name != ""
}

// Reference returns the callable JavaScript path for a registered tool name.
func Reference(name string) string {
	if isIdentifier(name) {
		return "tools." + name
	}
	quoted, _ := json.Marshal(name)
	return "tools[" + string(quoted) + "]"
}

func writeFields(out catalogWriter, parameters []toolapi.Parameter, native bool) {
	out.WriteString("{")
	for i, p := range parameters {
		if i > 0 {
			out.WriteByte(';')
		}
		if native {
			p.Name = toolapi.PublicKey(p.Name)
		}
		if isIdentifier(p.Name) {
			out.WriteString(p.Name)
		} else {
			writeLiteral(out, p.Name)
		}
		if !p.Required {
			out.WriteByte('?')
		}
		out.WriteByte(':')
		writeParameterType(out, p)
		// An object list's numeric bounds cannot be expressed with a TS
		// number. Keep them next to the field and validate at dispatch.
		if native && p.Kind == toolapi.Integer {
			out.WriteString(" /*")
			out.WriteString(strconv.Itoa(p.Min))
			out.WriteString("..")
			out.WriteString(strconv.Itoa(p.Max))
			out.WriteString("*/")
		}
	}
	out.WriteByte('}')
}

// Ordinary native names and enums need no escaping. Other values use the
// JSON encoder, including control bytes and JavaScript line separators.
func writeLiteral(out catalogWriter, s string) {
	if strings.IndexFunc(s, func(r rune) bool {
		return r < 32 || r > 126 || r == '"' || r == '\\' || r == '<' || r == '>' || r == '&'
	}) >= 0 {
		data, _ := json.Marshal(s)
		out.Write(data)
		return
	}
	out.WriteByte('"')
	out.WriteString(s)
	out.WriteByte('"')
}

func writeParameterType(out catalogWriter, p toolapi.Parameter) {
	switch {
	case len(p.Values) > 0:
		for index, value := range p.Values {
			if index > 0 {
				out.WriteString(" | ")
			}
			writeLiteral(out, value)
		}
	case p.Kind == toolapi.ObjectList:
		out.WriteString("readonly ")
		writeFields(out, p.Fields, false)
		out.WriteString("[]")
	default:
		out.WriteString(parameterType(p.Kind))
	}
}
