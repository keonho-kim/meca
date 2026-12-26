// Purpose: Encode large JSON originals into bounded compressed blocks with decoded text positions.
// Pattern: Pure content transformation using a caller-owned codec.
// Usage: Journal preparation and explicit migrations encode before publishing a payload index.
// Related: internal/storage/content/block_index.go, internal/storage/content/compression.go.
package content

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"slices"
	"strconv"
	"unicode/utf8"
)

// JSONStringChunkEnd keeps escapes, surrogate pairs and UTF-8 sequences together.
func JSONStringChunkEnd(body []byte, end int) int {
	// Invalid UTF-8 in a legacy string is decoded as replacement characters.
	// Retreat at most one rune, even for an arbitrary run of continuation bytes.
	start := max(0, end-(utf8.UTFMax-1))
	for end > start && end < len(body) && !utf8.RuneStart(body[end]) {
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

// One stream owns both buffers. The result borrows raw or decoded only until
// the next block, so a reader never retains an original-sized copy.
type blockText struct {
	encoded, decoded []byte
}

func (d *blockText) decode(raw []byte, quoted bool) ([]byte, error) {
	if !quoted || !bytes.ContainsAny(raw, jsonStringStops) && utf8.Valid(raw) {
		return raw, nil
	}
	d.encoded = slices.Grow(d.encoded[:0], len(raw)+2)
	d.encoded = append(d.encoded, '"')
	d.encoded = append(d.encoded, raw...)
	d.encoded = append(d.encoded, '"')
	decoded, err := jsontext.AppendUnquote(d.decoded[:0], d.encoded)
	if err == nil {
		d.decoded = decoded
		return decoded, nil
	}
	// Keep encoding/json's replacement behavior for lone surrogate escapes
	// in older originals while still rejecting malformed string fragments.
	var text string
	if err := json.Unmarshal(d.encoded, &text); err != nil {
		return nil, err
	}
	return []byte(text), nil
}
