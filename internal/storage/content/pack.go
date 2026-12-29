// Purpose: Separate large JSON values into an envelope and caller-resolved references.
// Pattern: Pure record transformation with a caller-owned payload write callback.
// Usage: SQLite packs a record and writes referenced payloads in the same transaction.
// Related: internal/storage/content/restore.go, internal/storage/sqlite/record_codec.go.
package content

import (
	"strconv"

	json "github.com/goccy/go-json"
)

const (
	Threshold       = 32 * 1024
	SharedThreshold = 512
	MaxBytes        = 512 * 1024 * 1024
)

func Pack(body []byte, sharedField string, put func([]byte) (string, error)) ([]byte, map[string]string, error) {
	minimum := Threshold
	if sharedField != "" {
		minimum = SharedThreshold
	}
	if len(body) <= minimum {
		return body, nil, nil
	}
	refs := map[string]string{}
	var pack func(json.RawMessage, []string) (json.RawMessage, error)
	pack = func(raw json.RawMessage, path []string) (json.RawMessage, error) {
		limit := Threshold
		if len(path) == 1 && path[0] == sharedField {
			limit = SharedThreshold
		}
		if (len(path) > 0 && len(raw) <= limit) || (len(path) == 0 && len(raw) <= minimum) {
			return raw, nil
		}
		opaque := len(path) > 0 && (path[len(path)-1] == "arguments" || path[len(path)-1] == "output" || path[len(path)-1] == "capture")
		if raw[0] == '"' || opaque {
			payload := []byte(raw)
			quote := false
			if raw[0] == '"' && embeddedJSONCandidate(raw) {
				var text string
				if json.Unmarshal(raw, &text) == nil {
					if decoded := []byte(text); json.Valid(decoded) {
						payload = decoded
						quote = true
					}
				}
			}
			id, err := put(payload)
			if err != nil {
				return nil, err
			}
			key, _ := json.Marshal(path)
			if quote {
				id = StringReference(id)
			}
			refs[string(key)] = id
			return json.RawMessage("null"), nil
		}
		switch raw[0] {
		case '{':
			return rewriteContainer(raw, func(fields map[string]json.RawMessage) error {
				for key, value := range fields {
					next, err := pack(value, append(path, key))
					if err != nil {
						return err
					}
					fields[key] = next
				}
				return nil
			})
		case '[':
			return rewriteContainer(raw, func(values []json.RawMessage) error {
				for i, value := range values {
					next, err := pack(value, append(path, strconv.Itoa(i)))
					if err != nil {
						return err
					}
					values[i] = next
				}
				return nil
			})
		}
		return raw, nil
	}
	packed, err := pack(body, nil)
	if err != nil {
		return nil, nil, err
	}
	return packed, refs, nil
}

// Ordinary source text cannot contain an embedded JSON value when its first
// unescaped nonspace byte is not a JSON value prefix. Escapes stay conservative.
func embeddedJSONCandidate(raw []byte) bool {
	for _, value := range raw[1:] {
		if value == '\\' {
			return true
		}
		if jsonSpace(value) {
			continue
		}
		switch value {
		case '{', '[', '-', 't', 'f', 'n':
			return true
		case '"':
			return false
		}
		return value >= '0' && value <= '9'
	}
	return false
}

// Decode and encode each JSON container once. Pack visits all keys, while
// Restore only visits paths containing selected references.
func rewriteContainer[T map[string]json.RawMessage | []json.RawMessage](raw json.RawMessage, edit func(T) error) (json.RawMessage, error) {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	if err := edit(value); err != nil {
		return nil, err
	}
	return json.MarshalWithOption(value, json.DisableHTMLEscape())
}
