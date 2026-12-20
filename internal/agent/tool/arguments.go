// Purpose: Decode and validate complete native tool argument objects against the declared parameter contract.
// Pattern: Pure parsing at the tool trust boundary.
// Usage: Runtime candidates and local execution validate the same schema before I/O.
// Related: internal/agent/tool/schema.go, internal/agent/tool/argument_error.go, internal/agent/tool/call.go.
package tool

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// Values contains only declared fields, decoded once and owned by the caller.
type Values map[string]any

func ValidateArguments(definition Definition, body json.RawMessage) (Values, error) {
	return ValidateRelated(definition, body, nil)
}

// ValidateRelated adds cross-field checks to the same response. Invalid fields
// are present with nil values. No partial arguments escape to execution.
func ValidateRelated(definition Definition, body json.RawMessage, check func(Values) ArgumentError) (Values, error) {
	return decodeObject(&definition, body, check)
}

func decodeObject(definition *Definition, body json.RawMessage, check func(Values) ArgumentError) (Values, error) {
	if len(body) > MaxArgumentsBytes || !utf8.Valid(body) {
		return nil, faults.Errorf(diagcatalog.ToolInvalidOrOversizedArguments)
	}
	var issues ArgumentError
	values, err := issues.object(definition, body)
	if err != nil {
		return nil, err
	}
	if check != nil {
		related := check(values)
		for _, issue := range related.Issues {
			issues.Add(issue.Field, issue.Expected, issue.Actual)
		}
		issues.Truncated = issues.Truncated || related.Truncated
	}
	if err := issues.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

// ReadValue borrows the original buffer. Never retain it past the next token.
func argumentDecoder(body []byte) *jsontext.Decoder {
	return jsontext.NewDecoder(bytes.NewBuffer(body), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
}

func (e *ArgumentError) object(def *Definition, body []byte) (Values, error) {
	decoder := argumentDecoder(body)
	if token, err := decoder.ReadToken(); err != nil || token.Kind() != '{' {
		return nil, faults.Errorf(diagcatalog.ToolArgumentsMustBeAJSONObject)
	}
	fields := make(Values)
	for decoder.PeekKind() != '}' {
		token, err := decoder.ReadToken()
		if err != nil || token.Kind() != '"' {
			return nil, faults.Errorf(diagcatalog.ToolInvalidArgumentKey)
		}
		key := token.String()
		if _, ok := fields[key]; ok {
			return nil, faults.Errorf(diagcatalog.ToolDuplicateArgument, safeKey(key))
		}
		if def == nil {
			if err := decoder.SkipValue(); err != nil {
				return nil, err
			}
			fields[key] = nil
			continue
		}
		i := slices.IndexFunc(def.Parameters, func(p Parameter) bool { return p.Name == key })
		if i < 0 {
			if err := decoder.SkipValue(); err != nil {
				return nil, err
			}
			e.Add(safeKey(key), "declared fields only", "unexpected field")
			if e.Truncated {
				return nil, e.Err()
			}
			continue
		}
		raw, err := decoder.ReadValue()
		if err != nil {
			return nil, err
		}
		p := def.Parameters[i]
		// Keep even invalid fields present so they are not also reported missing.
		if p.Kind == ObjectList || p.Kind == TextList || p.Kind == IntegerList {
			fields[key], err = e.list(p, raw)
			if err != nil {
				return nil, err
			}
		} else {
			v, actual := scalar(p, raw)
			if actual != "" {
				e.Add(key, p.Expected(), actual)
			}
			fields[key] = v
		}
	}
	if _, err := decoder.ReadToken(); err != nil {
		return nil, err
	}
	if _, err := decoder.ReadToken(); err != io.EOF {
		return nil, faults.Errorf(diagcatalog.ToolTrailingToolArguments)
	}
	if def != nil {
		for _, p := range def.Parameters {
			if _, ok := fields[p.Name]; !ok && p.Required {
				e.Add(p.Name, p.Expected(), "missing")
			}
		}
	}
	return fields, nil
}

func safeKey(key string) string {
	if key == "" || len(key) > 128 || strings.ContainsAny(key, "\r\n\x00") {
		return "<unknown field>"
	}
	return key
}

func (e *ArgumentError) list(p Parameter, raw jsontext.Value) (any, error) {
	if raw.Kind() != '[' {
		e.Add(p.Name, p.Expected(), inputKind(raw))
		return nil, nil
	}
	d := argumentDecoder(raw)
	if _, err := d.ReadToken(); err != nil {
		return nil, err
	}
	var objects []Values
	texts := []string{}
	numbers := []int64{}
	n := 0
	for d.PeekKind() != ']' {
		if n >= p.Max {
			e.Add(p.Name, p.Expected(), "too many items")
			return nil, nil
		}
		item, err := d.ReadValue()
		if err != nil {
			return nil, err
		}
		switch p.Kind {
		case ObjectList:
			if item.Kind() != '{' {
				e.Add(ItemField(p.Name, n), "object", inputKind(item))
				objects = append(objects, nil)
				break
			}
			start := len(e.Issues)
			fields, err := e.object(&Definition{Parameters: p.Fields}, item)
			if err != nil {
				return nil, err
			}
			if start < len(e.Issues) {
				prefix := ItemField(p.Name, n) + "."
				for i := start; i < len(e.Issues); i++ {
					e.Issues[i].Field = prefix + e.Issues[i].Field
				}
			}
			objects = append(objects, fields)
		case TextList:
			param := Parameter{Kind: Text, MaxBytes: p.MaxBytes}
			value, actual := scalar(param, item)
			if actual != "" {
				e.Add(ItemField(p.Name, n), param.Expected(), actual)
			} else {
				texts = append(texts, value.(string))
			}
		case IntegerList:
			var v int64
			if item.Kind() != '0' || json.Unmarshal(item, &v) != nil {
				e.Add(ItemField(p.Name, n), "positive integer", inputKind(item))
			} else if v < 1 || v > 1<<53-1 {
				e.Add(ItemField(p.Name, n), "integer 1..9007199254740991", "out of range")
			} else {
				numbers = append(numbers, v)
			}
		}
		n++
		if e.Truncated {
			return nil, e.Err()
		}
	}
	if n < p.MinimumItems() {
		e.Add(p.Name, p.Expected(), fmt.Sprintf("%d items", n))
	}
	switch p.Kind {
	case TextList:
		return texts, nil
	case IntegerList:
		return numbers, nil
	default:
		return objects, nil
	}
}

func inputKind(raw jsontext.Value) string {
	if k := raw.Kind(); k == 't' || k == 'f' {
		return "boolean"
	}
	return raw.Kind().String()
}

// The second result describes a rejected input without exposing the value.
func scalar(p Parameter, raw jsontext.Value) (any, string) {
	switch p.Kind {
	case JSONObject:
		if raw.Kind() != '{' {
			return nil, inputKind(raw)
		}
		if len(raw) > p.MaxBytes {
			return nil, fmt.Sprintf("%d bytes", len(raw))
		}
		if !raw.IsValid() {
			return nil, "invalid object"
		}
		return json.RawMessage(bytes.Clone(raw)), ""
	case Integer:
		var n int
		if raw.Kind() != '0' || json.Unmarshal(raw, &n) != nil {
			return nil, inputKind(raw)
		}
		if n < p.Min || n > p.Max {
			return nil, "out of range"
		}
		return n, ""
	case Text, LiteralPath, SingleLineText:
		if raw.Kind() != '"' {
			return nil, inputKind(raw)
		}
	default:
		return nil, "unsupported parameter"
	}
	var text string
	if p.Kind == SingleLineText {
		if len(raw) > 2+12*p.Max || jsonv2.Unmarshal(raw, &text) != nil || !validShortLine(text, p.Max, p.AllowEmpty) {
			return nil, "invalid single line"
		}
	} else if bytes.IndexByte(raw, '\\') < 0 {
		// ReadValue has already validated the string token and the document is UTF-8.
		text = string(raw[1 : len(raw)-1])
	} else if err := json.Unmarshal(raw, &text); err != nil || strings.ContainsRune(text, 0) {
		return nil, "invalid string"
	}
	if len(p.Values) > 0 && !slices.Contains(p.Values, text) {
		return nil, "unsupported choice"
	}
	if p.Kind != SingleLineText && len(text) > p.MaxBytes {
		return nil, fmt.Sprintf("%d UTF-8 bytes", len(text))
	}
	if !p.AllowEmpty && strings.TrimSpace(text) == "" {
		return nil, "blank string"
	}
	if p.Kind == LiteralPath && strings.ContainsAny(text, "\r\n") {
		return nil, "line breaks"
	}
	return text, ""
}

func validShortLine(text string, maxCharacters int, allowEmpty bool) bool {
	visible, count := false, 0
	for _, character := range text {
		count++
		if count > maxCharacters || unicode.IsControl(character) || unicode.In(character, unicode.Zl, unicode.Zp, unicode.Bidi_Control) {
			return false
		}
		visible = visible || unicode.In(character, unicode.L, unicode.N, unicode.P, unicode.S)
	}
	return visible || allowEmpty && text == ""
}
