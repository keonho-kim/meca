// Purpose: Encode large JSON originals into bounded compressed blocks with decoded text positions.
// Pattern: Pure content transformation using a caller-owned codec.
// Usage: Journal preparation and explicit migrations encode before publishing a payload index.
// Related: internal/storage/content/block_index.go, internal/storage/content/compression.go.
package content

import (
	"bytes"
	"encoding/json"
	"strconv"
	"unicode/utf8"
)

// JSONStringChunkEnd keeps escape, surrogate and UTF-8 pairs together in a validated string fragment.
func JSONStringChunkEnd(body []byte, end int) int {
	for end < len(body) && !utf8.RuneStart(body[end]) {
		end--
	}
	for at := 0; at < end; {
		next := bytes.IndexByte(body[at:end], '\\')
		if next < 0 {
			break
		}
		at += next
		width := 2
		if at+1 < len(body) && body[at+1] == 'u' {
			width = 6
			if at+12 <= len(body) && body[at+6] == '\\' && body[at+7] == 'u' {
				high, e1 := strconv.ParseUint(string(body[at+2:at+6]), 16, 16)
				low, e2 := strconv.ParseUint(string(body[at+8:at+12]), 16, 16)
				if e1 == nil && e2 == nil && high >= 0xd800 && high <= 0xdbff && low >= 0xdc00 && low <= 0xdfff {
					width = 12
				}
			}
		}
		if at+width > end {
			return at
		}
		at += width
	}
	return end
}

func BlockText(raw []byte, quoted bool) ([]byte, error) {
	if !quoted {
		return raw, nil
	}
	if !bytes.ContainsAny(raw, jsonStringStops) && utf8.Valid(raw) {
		return raw, nil
	}
	encoded := make([]byte, len(raw)+2)
	encoded[0], encoded[len(encoded)-1] = '"', '"'
	copy(encoded[1:], raw)
	var text string
	if err := json.Unmarshal(encoded, &text); err != nil {
		return nil, err
	}
	return []byte(text), nil
}
