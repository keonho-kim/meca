// Purpose: Decode declared scalar fields and describe invalid values without echoing them.
// Pattern: Typed JSON input boundary.
// Usage: The object and list validators pass already parsed tokens.
// Related: internal/agent/tool/arguments.go, internal/agent/tool/schema.go.
package tool

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

func inputKind(raw jsontext.Value) string {
	if k := raw.Kind(); k == 't' || k == 'f' {
		return "boolean"
	}
	return raw.Kind().String()
}

// The second result describes a rejected input without exposing the value.
func scalar(p Parameter, raw jsontext.Value) (any, string) {
	switch p.Kind {
	case Boolean:
		if k := raw.Kind(); k == 't' || k == 'f' {
			return k == 't', ""
		}
		return nil, inputKind(raw)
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
