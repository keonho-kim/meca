// Purpose: Rewrite completed Code Mode JSON without retaining a tree or changing ordered values.
// Pattern: Bounded streaming transformation with a verified fallback.
// Usage: Selector admits scratch space before Encode prepares a model-only candidate.
// Related: internal/agent/context/representation/selector.go, internal/agent/context/representation/verify.go.
package representation

import (
	"encoding/json/jsontext"
	"io"
	"strings"
)

const (
	maxBytes = 1 << 20
	maxNodes = 32768
	maxDepth = 32
)

// WorkspaceBytes reserves full-body decoder/encoder buffers, duplicate-name
// bookkeeping and bounded-depth state. No parsed value tree is retained.
// The logical reservation is separate from the Go heap and process RSS.
func WorkspaceBytes(source string) int64 {
	if len(source) < 1024 || len(source) > maxBytes || !needsRewrite(source) {
		return 0
	}
	return 32*int64(len(source)) + 64*1024
}

// Encode preserves field/element order and number spellings. The standard
// decoder rejects duplicate names, invalid UTF-8 and lone UTF-16 surrogates.
func Encode(source string) string {
	if WorkspaceBytes(source) == 0 {
		return source
	}
	decoder := jsontext.NewDecoder(strings.NewReader(source))
	open, err := decoder.ReadToken()
	if err != nil || open.Kind() != '{' {
		return source
	}
	var out strings.Builder
	out.Grow(len(source) + 1)
	// Only the strict decoder supplies tokens. Rechecking the same names in the
	// writer would retain another object-name set without adding a boundary.
	encoder := jsontext.NewEncoder(&out, jsontext.AllowDuplicateNames(true))
	if encoder.WriteToken(open) != nil {
		return source
	}
	nodes, status, completed := 1, false, true
	for decoder.StackDepth() > 0 {
		depth := decoder.StackDepth()
		parent, index := decoder.StackIndex(depth)
		token, err := decoder.ReadToken()
		if err != nil || decoder.StackDepth() > maxDepth {
			return source
		}
		kind := token.Kind()
		closing := kind == '}' || kind == ']'
		name := parent == '{' && index%2 == 0 && !closing
		if !name && !closing {
			nodes++
			if nodes > maxNodes {
				return source
			}
		}
		if depth == 1 && !closing {
			if name {
				status = token.String() == "status"
			} else if status {
				completed = kind == '"' && token.String() == "completed"
			}
		}
		// Write the borrowed token before advancing its decoder. Raw numbers are
		// never converted to floating point; strings use standard JSON escaping.
		if encoder.WriteToken(token) != nil {
			return source
		}
	}
	if _, err := decoder.ReadToken(); err != io.EOF || !completed {
		return source
	}
	candidate := strings.TrimSuffix(out.String(), "\n")
	if candidate == source || len(candidate) > maxBytes || !Equivalent(source, candidate) {
		return source
	}
	if len(candidate) < len(source)/2 {
		return strings.Clone(candidate)
	}
	return candidate
}

// Already compact text needs no parser, output buffer or memory reservation.
func needsRewrite(source string) bool {
	quoted := false
	for i := 0; i < len(source); i++ {
		switch source[i] {
		case '"':
			quoted = !quoted
		case '\\':
			if quoted && i+1 < len(source) {
				i++
				if source[i] == 'u' || source[i] == '/' {
					return true
				}
			}
		case ' ', '\n', '\r', '\t':
			if !quoted {
				return true
			}
		}
	}
	return false
}
