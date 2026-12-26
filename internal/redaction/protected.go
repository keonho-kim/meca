// Purpose: Reject protected content before opaque or JSON-encoded native state reaches storage or models.
// Pattern: Structured secret validation boundary.
// Usage: Agent generation and context projection validate state and nested JSON argument strings.
// Related: internal/redaction/json.go, internal/agent/run/generate.go, internal/agent/context/projection.go.
package redaction

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// CheckProtected inspects JSON string values, including JSON serialized inside a
// string, without changing signed provider bytes. Non-JSON opaque state still
// receives the normal text check. Encrypted bytes remain provider-owned.
func CheckProtected(body []byte, redact func(string) string) error {
	text := string(body)
	if redact(text) != text {
		return faults.Errorf(diagcatalog.RedactionNativeStateContainsProtectedContent)
	}
	return checkJSONProtected(text, body, redact, 0)
}

func checkJSONProtected(body string, raw []byte, redact func(string) string, depth int) error {
	body = strings.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' && body[0] != '[' && body[0] != '"' {
		return nil
	}
	if depth > 64 {
		return faults.Errorf(diagcatalog.RedactionNativeStateJSONNestingExceedsLimit)
	}
	// At the outer boundary validation can borrow the original bytes.
	// Nested JSON exists only in the already decoded string.
	if raw == nil {
		raw = []byte(body)
	} else {
		raw = bytes.TrimSpace(raw)
	}
	if !json.Valid(raw) {
		return nil
	}
	if !utf8.ValidString(body) {
		return faults.Errorf(diagcatalog.RedactionInvalidCompleteUTFJSON)
	}
	return walkJSONStrings(body, func(_, _ int, value string) error {
		if redact(value) != value {
			return faults.Errorf(diagcatalog.RedactionNativeStateContainsProtectedContent)
		}
		return checkJSONProtected(value, nil, redact, depth+1)
	})
}
