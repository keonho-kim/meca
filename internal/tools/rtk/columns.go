// Purpose: Compact complete repeated JSON records without guessing a tool's schema.
// Pattern: Transpose matching records, then filter at most one residual text column.
// Usage: The model projection calls Rows only for verified original arrays.
// Related: internal/tools/rtk/column_text.go, internal/agent/run/returned_text.go.
package rtk

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
)

// Append raw JSON values in row order. IDs and prices never pass through
// float64. A repeated value needs only one copy until a difference appears.
type column struct {
	key            string
	data           []byte
	repeated, text bool
}

func (c *column) add(v []byte, n int) {
	if n == 0 {
		c.data = append([]byte{'['}, v...)
		c.repeated = true
		c.text = v[0] == '"'
		return
	}
	if c.repeated {
		if bytes.Equal(c.data[1:], v) {
			return
		}
		width := len(c.data)
		for i := 1; i < n; i++ {
			c.data = append(c.data, ',')
			c.data = append(c.data, c.data[1:width]...)
		}
		c.repeated = false
	}
	c.text = c.text && v[0] == '"'
	c.data = append(c.data, ',')
	c.data = append(c.data, v...)
}

// An array of objects with identical keys in identical order forms a table.
// A scalar array is one unnamed column. Mixed record shapes stay unchanged.
func readColumns(raw []byte) ([]column, int) {
	d := jsontext.NewDecoder(bytes.NewBuffer(raw))
	if _, err := d.ReadToken(); err != nil {
		return nil, 0
	}
	var cols []column
	n := 0
	for d.PeekKind() != ']' {
		if raw[1] != '{' {
			if d.PeekKind() == '{' || d.PeekKind() == '[' {
				return nil, 0
			}
			v, err := d.ReadValue()
			if err != nil {
				return nil, 0
			}
			if n == 0 {
				cols = append(cols, column{})
			}
			cols[0].add(v, n)
		} else {
			if d.PeekKind() != '{' {
				return nil, 0
			}
			if _, err := d.ReadToken(); err != nil {
				return nil, 0
			}
			i := 0
			for d.PeekKind() != '}' {
				k, err := d.ReadToken()
				if err != nil {
					return nil, 0
				}
				if n == 0 {
					// Avoid growing an index for a very wide, shallow object.
					if (i+1)*64 > len(raw) {
						return nil, 0
					}
					cols = append(cols, column{key: k.String()})
				} else if i >= len(cols) || cols[i].key != k.String() {
					return nil, 0
				}
				v, err := d.ReadValue()
				if err != nil {
					return nil, 0
				}
				cols[i].add(v, n)
				i++
			}
			if i == 0 || i != len(cols) {
				return nil, 0
			}
			if _, err := d.ReadToken(); err != nil {
				return nil, 0
			}
		}
		n++
	}
	if _, err := d.ReadToken(); err != nil || int(d.InputOffset()) != len(raw) || n < 2 {
		return nil, 0
	}
	return cols, n
}

type table struct {
	Count   int             `json:"rowCount"`
	Columns json.RawMessage `json:"columns,omitempty"`
	Values  json.RawMessage `json:"values,omitempty"`
	Saved   string          `json:"saved_output,omitempty"`
}

// Rows accepts compact JSON. Keep full positional values unless a smaller
// representation wins. Only unambiguous text, never JSON syntax, goes to RTK.
func Rows(ctx context.Context, raw []byte, ref string) View {
	if ctx.Err() != nil || len(raw) < MinBytes || raw[0] != '[' {
		return View{}
	}
	cols, count := readColumns(raw)
	if count == 0 {
		return View{}
	}
	view := table{Count: count}
	var candidate *column
	var lines string
	for i := range cols {
		c := &cols[i]
		if c.repeated {
			c.data = append(append([]byte(`{"constant":`), c.data[1:]...), '}')
			continue
		}
		if !c.text && c.numberRange() {
			continue
		}
		c.data = append(c.data, ']')
		if c.text && len(c.data) >= MinBytes {
			text := c.compactText()
			if len(text) >= MinBytes && (candidate == nil || len(c.data) > len(candidate.data)) {
				candidate, lines = c, text
			}
		}
	}
	truncated := candidate != nil && candidate.filter(ctx, lines)
	if truncated {
		view.Saved = ref
	}
	if raw[1] != '{' {
		view.Values = cols[0].data
	} else {
		body := []byte{'{'}
		for i, c := range cols {
			if i != 0 {
				body = append(body, ',')
			}
			body, _ = jsontext.AppendQuote(body, c.key)
			body = append(body, ':')
			body = append(body, c.data...)
		}
		view.Columns = append(body, '}')
	}
	b, err := json.Marshal(view)
	if err != nil || len(b) >= len(raw)*3/4 {
		return View{}
	}
	return View{b, truncated}
}

// An integer column can be a complete inclusive range. Do not infer missing
// values, change numeric spellings or round IDs through JavaScript numbers.
func (c *column) numberRange() bool {
	if !digit(c.data[1]) {
		return false
	}
	var numbers progression
	for v := range bytes.SplitSeq(c.data[1:], []byte{','}) {
		if !numbers.add(string(v)) {
			return false
		}
	}
	body, err := json.Marshal(numbers)
	if err != nil || len(body) >= len(c.data) {
		return false
	}
	c.data = body
	return true
}
